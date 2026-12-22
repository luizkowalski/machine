# Replenishment — in Ruby, not SQL

The bounded pool needs something to keep it filled as reservers drain it. Doing this in SQL/PL-pgSQL is awkward and hard to test; doing it in Ruby with one advisory-lock call is straightforward and lives where the rest of your business logic does.

## Model shape

```ruby
class ReservationUnit < ApplicationRecord
  self.table_name = "reservation_units"

  POOL_CAP   = 1_000
  LOW_WATER  = 200

  def self.reserve(shop_id:, item_id:, location_id:, quantity:, reservation_id:, ttl: 10.minutes)
    sql = <<~SQL
      WITH picked AS (
        SELECT unit_id
        FROM reservation_units
        WHERE shop_id = $1 AND item_id = $2 AND location_id = $3
        ORDER BY unit_id
        LIMIT $4
        FOR UPDATE SKIP LOCKED
      ),
      moved AS (
        DELETE FROM reservation_units u
        USING picked p
        WHERE u.shop_id = $1 AND u.item_id = $2 AND u.location_id = $3
          AND u.unit_id = p.unit_id
        RETURNING u.unit_id
      )
      INSERT INTO reserved_quantities
        (shop_id, item_id, location_id, reservation_id, unit_id, expires_at)
      SELECT $1, $2, $3, $5, unit_id, $6
      FROM moved
      RETURNING unit_id
    SQL

    result = connection.exec_query(
      sql, "ReservationUnit#reserve",
      [shop_id, item_id, location_id, quantity, reservation_id, ttl.from_now]
    )
    result.rows.flatten
  end

  # Runs in its OWN transaction, separate from the caller's. Single-flight per
  # (item, location) via a transaction-scoped advisory lock.
  def self.replenish(shop_id:, item_id:, location_id:)
    transaction(requires_new: true) do
      lock_key = ["replenish", item_id, location_id].join(":").hash
      connection.execute("SELECT pg_advisory_xact_lock(#{lock_key})")

      current = where(shop_id:, item_id:, location_id:).count
      return if current >= LOW_WATER

      available = InventoryLedger.available_units(item_id:, location_id:)
      to_add    = [POOL_CAP - current, available].min
      return if to_add <= 0

      insert_all(
        Array.new(to_add) { { shop_id:, item_id:, location_id: } },
        returning: false
      )
    end
  end
end
```

A few things worth noting:

- **`requires_new: true`** opens a real new transaction (a SAVEPOINT in nested-transaction cases, but the call site below opens replenishment from outside any other transaction, so it's a top-level transaction in practice). The point: **replenishment never runs inside the reserve transaction.**
- **`pg_advisory_xact_lock(bigint)`** takes a bigint key. Ruby's `String#hash` returns an `Integer` that fits a signed 64-bit, which is what PG expects. You can also use `hashtextextended('key', 0)` server-side; either works.
- **Re-check the count after acquiring the lock.** While you were waiting, another transaction may have already refilled.
- **`insert_all`** with no `unit_id` keys lets the column default (`uuidv7()`) generate the IDs.

## Reserve flow at the call site

```ruby
class Reservation
  class InsufficientStock < StandardError; end

  MAX_REPLENISH_RETRIES = 1

  def self.create(shop_id:, item_id:, location_id:, quantity:, reservation_id:)
    return existing_for(reservation_id) if exists?(reservation_id)

    retries = 0
    loop do
      unit_ids = ReservationUnit.reserve(
        shop_id:, item_id:, location_id:, quantity:, reservation_id:
      )
      return new(id: reservation_id, unit_ids: unit_ids) if unit_ids.size == quantity

      raise InsufficientStock if retries >= MAX_REPLENISH_RETRIES

      # Pool was short. Release what we got, replenish in its own transaction, retry.
      release(unit_ids, reservation_id) if unit_ids.any?
      ReservationUnit.replenish(shop_id:, item_id:, location_id:)
      retries += 1
    end
  end
end
```

Notes:

- **Idempotency check up front** (`exists?(reservation_id)`). A retried checkout call returns the existing reservation rather than reserving more units.
- **Bounded retry.** One retry after replenishment is enough. If you still can't fill, the ledger is genuinely short — surface `InsufficientStock`.
- **Release partial reservations before retrying.** If you got 2 of 3, don't strand those 2 — return them to the pool before the retry. The simplest "release" is a `DELETE FROM reserved_quantities WHERE reservation_id = $1 RETURNING ...` followed by re-inserting into `reservation_units` (or just delete and let the next replenishment refill).

## Why an advisory lock (and not just `INSERT ... ON CONFLICT`)

You might think you can skip the advisory lock by letting concurrent replenishers all race to insert and rely on unique constraints. It works for correctness but is terrible for throughput:

- N reservers all read the ledger and compute "I need to insert 200 rows."
- N of them try to insert 200 rows each.
- N-1 of those transactions hit constraint violations and abort. PostgreSQL doesn't auto-retry inside an aborted transaction.
- You burn dozens of aborted transactions to do one logical replenishment.

The advisory lock costs one cheap function call and turns the herd into a single replenishment + a bunch of cheap re-checks.

## Inline vs background

The pattern above does **inline** replenishment — the reserver triggers a refill when it sees a short pool. That's the safety net.

In addition, a **background poller** (Solid Queue recurring job) should top up `(item, location)` pairs that are below `LOW_WATER`, on an interval of a few seconds. That keeps the inline path rare. The two paths use the same `ReservationUnit.replenish` method; the advisory lock ensures they don't double-fill.

```ruby
class ReplenishPoolsJob < ApplicationJob
  def perform
    # Find (item, location) pairs whose pool is below LOW_WATER. The actual
    # query depends on how you store the bound (a materialized view summing
    # the pool count per pair is the usual approach for thousands of SKUs).
    LowPoolPairs.each do |row|
      ReservationUnit.replenish(
        shop_id: row.shop_id, item_id: row.item_id, location_id: row.location_id
      )
    end
  end
end
```

## Cold start

The first reserve for any `(item, location)` will fall through to inline replenishment because the pool is empty. That's fine — it's a one-time cost and only on the cold path. If you want to avoid it, warm the pools at deploy time from a job that walks the ledger for items likely to be hot (anything with sales in the last 24h, for example).

## What this doesn't do

- **It doesn't reserve across multiple locations.** Reserve is single-location by construction. If you need a fallback waterfall, do it in the caller — try location A, on `InsufficientStock` try B, etc.
- **It doesn't extend or shorten an existing reservation's TTL.** That's a separate `UPDATE reserved_quantities SET expires_at = ...` and is straightforward to add.
- **It doesn't handle returns or refunds.** Those write positive-delta rows to the ledger; the next background replenishment cycle picks the new availability up.
