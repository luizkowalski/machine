---
name: inventory-reservation-postgresql
description: Use when designing or reviewing inventory reservation, oversell protection, ticket/seat hold, or any "claim N of M units" system on PostgreSQL (14+, with PostgreSQL 18 niceties called out). Apply whenever the user mentions reservations, holds, overselling, flash sales, SKIP LOCKED, row-level locking under contention, or asks how to model a bounded pool of consumable units. Pattern is inspired by Shopify's MySQL design (one row per unit, bounded pool, SKIP LOCKED) but adapted for PostgreSQL's MVCC model and for Rails-side orchestration. Even if the user only says "scaling reservations" or "redis to postgres for holds", use this skill before writing schema or SQL.
---

# Inventory reservation on PostgreSQL

## The idea

The naive design — one row per item with a `quantity` column — falls apart under concurrency. Every reservation contends on the same row; you get lock waits, deadlocks, and a hard throughput ceiling.

The pattern instead:

- **One row per sellable unit.** An item with 10 units has 10 rows.
- **`SELECT ... FOR UPDATE SKIP LOCKED`** so concurrent reservers skip past locked rows and grab different ones — no two reservers contend on the same row.
- **Bounded pool, not full inventory.** Cap the per-`(item, location)` row count (e.g. 1,000) and let a replenishment process top it up from the inventory ledger (the source of truth). Without a cap the index scan that backs `SKIP LOCKED` slows as the table grows.
- **Same database as the ledger.** Reservations and ledger writes participate in one ACID transaction — no split-brain like a Redis + SQL setup.

Source for the design: [shopify.engineering/scaling-inventory-reservations](https://shopify.engineering/scaling-inventory-reservations). This skill captures the pattern, not a faithful port — and adapts it to PostgreSQL and Rails.

## Two tables

```
reservation_units                              -- bounded pool of "available" rows
  (shop_id, item_id, location_id, unit_id)  PK

reserved_quantities                            -- rows held for an in-flight checkout
  (shop_id, item_id, location_id, reservation_id, unit_id)  PK
  expires_at TIMESTAMPTZ NOT NULL
```

- **Reserve** moves N rows from `reservation_units` → `reserved_quantities`.
- **Claim** (at payment success) deletes from `reserved_quantities` and writes a negative delta to the inventory ledger.
- **Expire sweeper** deletes expired rows from `reserved_quantities`; replenishment refills the pool from the ledger.

Full DDL, indexes, and storage settings are in [references/schema.md](references/schema.md).

## Reserve SQL

```sql
-- One atomic transaction. PostgreSQL's default isolation is READ COMMITTED,
-- which is what you want here.
WITH picked AS (
  SELECT unit_id
  FROM reservation_units
  WHERE shop_id = $1
    AND item_id = $2
    AND location_id = $3       -- single location; see "single-location" below
  ORDER BY unit_id
  LIMIT $4                     -- quantity requested
  FOR UPDATE SKIP LOCKED
),
moved AS (
  DELETE FROM reservation_units u
  USING picked p
  WHERE u.shop_id = $1
    AND u.item_id = $2
    AND u.location_id = $3
    AND u.unit_id = p.unit_id
  RETURNING u.unit_id
)
INSERT INTO reserved_quantities
  (shop_id, item_id, location_id, reservation_id, unit_id, expires_at)
SELECT $1, $2, $3, $5, unit_id, $6
FROM moved
RETURNING unit_id;
```

If the returned row count is less than `$4`, the pool was short. The Ruby caller decides whether to replenish-and-retry or surface "insufficient stock" (see [references/replenishment.md](references/replenishment.md)).

## Claim SQL

```sql
WITH released AS (
  DELETE FROM reserved_quantities
  WHERE reservation_id = $1
  RETURNING item_id, location_id
)
INSERT INTO inventory_ledger (item_id, location_id, delta, reason, order_id)
SELECT item_id, location_id, -count(*), 'claim', $2
FROM released
GROUP BY item_id, location_id;
```

Reserve touches both tables; **claim touches only `reserved_quantities` and the ledger.** That asymmetry is what gives us a consistent lock-acquisition order across the hot paths.

## Single-location reservations

The reserve SQL above filters on one `location_id`. Don't be tempted to use `location_id = ANY(array)` plus `ORDER BY unit_id` — that will happily split a single reservation across multiple locations (2 units from LA, 1 from NY), which is almost never what you want.

If the buyer's cart can be fulfilled from any of several locations, do a **waterfall in Ruby**: try location A, if you get fewer rows than requested release them and try location B, and so on. The cost is a few extra cheap transactions; the benefit is a single-location reservation guarantee.

## Replenishment lives in Ruby

The Shopify post does replenishment in SQL/stored procedures. We don't. ActiveRecord with a PostgreSQL advisory lock is plenty, and it keeps logic where you can test it.

The shape: when a reserve returns fewer rows than requested, call `ReservationUnit.replenish(...)` **in its own transaction** (not the reserve transaction), then retry the reserve once. The replenisher takes a transaction-scoped advisory lock keyed on `(item_id, location_id)` so concurrent reservers serialize on the refill instead of stampeding.

Full Ruby implementation, single-flight pattern, and retry shape are in [references/replenishment.md](references/replenishment.md). The key constraint: **inline replenishment must commit in its own transaction**, not inside the reserve transaction. Otherwise you can deadlock with the sweeper or with concurrent replenishers.

## Idempotency

A retried checkout call with the same `reservation_id` should not produce a second reservation. Two approaches:

1. **Check first.** Before reserving, `SELECT 1 FROM reserved_quantities WHERE reservation_id = $1 LIMIT 1`. If any row exists, return the existing reservation.
2. **Constraint-first.** Make `(reservation_id, unit_id)` unique (it is, given the PK) and let the second attempt's INSERT fail on the existing rows. Less efficient under retries, simpler to reason about.

Either way, **document the choice**. Reservations without idempotency are a latent bug factory; the skill caller will see the problem in production, not in tests.

## Lock ordering — the rule that prevents most deadlocks

Reserve always touches `reservation_units` **before** `reserved_quantities` (the `SELECT ... FOR UPDATE SKIP LOCKED` is the lock-acquiring step). Claim only touches `reserved_quantities` and the ledger. Sweeper deletes from `reserved_quantities` only; refills happen via the replenishment path, not the sweeper.

This is a discipline, not a proof — PostgreSQL still detects deadlocks at runtime and aborts one transaction with `40P01`. But following the discipline makes the deadlock cases extremely rare. The two ways to break it:

- Running replenishment **inside** the reserve transaction (acquires `reservation_units` locks twice in different orders).
- A sweeper that both `DELETE`s from `reserved_quantities` and `INSERT`s into `reservation_units` in the same transaction (acquires locks in the opposite order from reserve). Keep the sweeper to delete-only and let replenishment refill.

## What's different on PostgreSQL vs the original MySQL design

A few of Shopify's specific decisions don't transfer:

- **Isolation level.** They lowered MySQL from `REPEATABLE READ` to `READ COMMITTED` to dodge gap locks. PostgreSQL is **already** `READ COMMITTED` by default — no change needed. Don't run these transactions at `SERIALIZABLE`: SSI takes predicate locks on the scan, and combined with `SKIP LOCKED`'s point of maximizing concurrency, you'll see frequent `40001 serialization_failure` retries.
- **Gap locks.** PostgreSQL doesn't take InnoDB-style gap locks under READ COMMITTED or REPEATABLE READ. The MySQL-specific gap/supremum lock discussion in the original doesn't translate.
- **Composite primary key motivation.** In InnoDB, a PK matching the WHERE clause halves the row locks (clustered + secondary index). PostgreSQL is heap-organized; there's no clustered index, and no lock doubling. You still want **an index** that matches the reserve predicate, but whether you use a composite PK or a surrogate `bigserial` PK + unique index makes no throughput difference. Pick whichever is convenient for foreign keys from your other tables.

## PostgreSQL 18 niceties

These aren't required but help if you're on PG 18:

- **`uuidv7()` for `unit_id`.** Time-ordered UUIDs append to the right of the B-tree, so insert-heavy replenishment doesn't fragment the index the way random UUIDv4 does.
- **B-tree skip scan.** Helps ad-hoc queries that filter on a non-leading column of a composite index. Doesn't affect the hot reserve path (which filters on the full leading prefix), but means you don't need extra indexes for occasional admin queries.
- **Asynchronous I/O for sequential and bitmap heap scans.** Speeds up the expiration sweeper and any backfill jobs. No effect on the OLTP reserve path (all index lookups).

## The lesson worth not skipping

Shopify's hardest finding wasn't about SKIP LOCKED. The reservation queries were fast. The throughput ceiling came from **other parts of the checkout path holding database connections too long** — the pool was already mostly depleted by the time reservations got there. Cleaning the unrelated long-running transactions on the same database removed 50% of reads and 33% of transactions, and the ceiling moved.

Before you assume your reserve queries are the bottleneck, instrument **connection hold time per caller**. [references/observability.md](references/observability.md) shows how, in PostgreSQL — `application_name`, query-tag comments, `pg_stat_activity`, and PgBouncer pool stats.

## Operational tuning checklist

- `fillfactor = 70` on both tables — reduces page splits on the insert side and gives autovacuum more headroom.
- `autovacuum_vacuum_scale_factor = 0.02` and `autovacuum_vacuum_insert_scale_factor = 0.02` per-table — these tables churn fast; defaults let bloat accumulate.
- Use PgBouncer (or PgCat) in **transaction** mode. Reserve and claim are short transactions that fit transaction pooling perfectly.
- `statement_timeout` on the reserve path (e.g. 250ms) — if the pool genuinely can't serve a reserve quickly, fail fast rather than holding a connection.
- Reserve/replenishment reads **must hit the primary**. Stale replica reads of the pool or ledger lead to overselling.

## Pitfalls

- **Holding the reserve transaction open across HTTP I/O** (payment processor, webhooks). The whole point of `SKIP LOCKED` is that transactions are tiny.
- **Replenishing inside the reserve transaction** — must be a separate transaction (see replenishment.md).
- **`location_id = ANY(array)` in the reserve query.** Splits reservations across locations silently.
- **`SERIALIZABLE` isolation.** Frequent serialization failures under contention.
- **Sweeper that inserts back into `reservation_units`.** Breaks the lock-ordering discipline and can lose units if `ON CONFLICT DO NOTHING` fires. Keep the sweeper delete-only.
- **`UUIDv4` for `unit_id` on PG 18+.** Works, but fragments the B-tree. Use `uuidv7()`.

## What this skill deliberately doesn't cover

- The inventory ledger's own schema and write path (treated as existing).
- Refunds, cancellations, reservation extension — domain-specific, but the schema accommodates all of them with one or two more methods on the model.
- Multi-currency, tax, fulfillment routing — orthogonal to inventory holding.
- Audit logging beyond the ledger — add a separate append-only `reservation_events` table if you need compliance trail.

## Reference files

- [references/schema.md](references/schema.md) — DDL, indexes, storage settings, expiration sweeper
- [references/replenishment.md](references/replenishment.md) — Ruby/Rails implementation, advisory lock pattern, retry shape
- [references/observability.md](references/observability.md) — query tagging, `pg_stat_activity`, finding who holds connections
