# Schema reference

DDL, indexes, and physical-storage settings. PostgreSQL 14+; PG 18 features noted inline.

## Tables

```sql
CREATE TABLE reservation_units (
  shop_id          BIGINT       NOT NULL,
  item_id          BIGINT       NOT NULL,
  location_id      BIGINT       NOT NULL,
  unit_id          UUID         NOT NULL DEFAULT uuidv7(),  -- PG 18; see below
  available_since  TIMESTAMPTZ  NOT NULL DEFAULT now(),
  PRIMARY KEY (shop_id, item_id, location_id, unit_id)
) WITH (fillfactor = 70);

CREATE TABLE reserved_quantities (
  shop_id          BIGINT       NOT NULL,
  item_id          BIGINT       NOT NULL,
  location_id      BIGINT       NOT NULL,
  reservation_id   UUID         NOT NULL,
  unit_id          UUID         NOT NULL,
  expires_at       TIMESTAMPTZ  NOT NULL,
  PRIMARY KEY (shop_id, item_id, location_id, reservation_id, unit_id)
) WITH (fillfactor = 70);

CREATE INDEX reserved_quantities_by_reservation
  ON reserved_quantities (reservation_id);

CREATE INDEX reserved_quantities_by_expiry
  ON reserved_quantities (expires_at);
```

`reservation_units` doesn't need a secondary index — its PK already serves the reserve query (`WHERE shop_id=? AND item_id=? AND location_id=? ORDER BY unit_id`).

`reserved_quantities_by_reservation` supports the claim path and idempotency check (`WHERE reservation_id = $1`).

`reserved_quantities_by_expiry` supports the expiration sweeper.

## On `uuidv7()`

PostgreSQL 18 ships a built-in `uuidv7()` returning time-ordered UUIDs. New rows append to the right of the B-tree — much friendlier for insert-heavy workloads than UUIDv4 (`gen_random_uuid()`), which scatters inserts and causes page splits.

On PG <18, use `gen_random_uuid()` and accept some bloat, or use Ruby's `SecureRandom.uuid_v7` (Ruby 3.3+) and supply the value from the app side.

## On the composite primary key

In MySQL/InnoDB the composite PK reduces row lock counts. In PostgreSQL it doesn't — heap-organized tables don't have clustered indexes, and there's no lock doubling.

The reason to still use a composite PK here is that it **is** the index that serves the hot reserve query, so you don't need a second one. A surrogate `BIGINT` PK + a separate `(shop_id, item_id, location_id, unit_id)` UNIQUE index works just as well. Pick whichever is more convenient for foreign keys.

## Storage settings

```sql
ALTER TABLE reservation_units SET (
  fillfactor = 70,
  autovacuum_vacuum_scale_factor = 0.02,
  autovacuum_vacuum_insert_scale_factor = 0.02,
  autovacuum_analyze_scale_factor = 0.05,
  autovacuum_vacuum_cost_limit = 2000
);
ALTER TABLE reserved_quantities SET (...same...);
```

- **`fillfactor = 70`**: leaves free space per page so newly-inserted UUIDv7 rows (which cluster to the page boundary) don't immediately split, and so vacuum has room to reclaim. The workload is insert/delete-heavy with virtually no UPDATEs, so this isn't about HOT updates — it's about page-split avoidance and vacuum headroom.
- **`autovacuum_vacuum_scale_factor = 0.02`**: triggers a regular vacuum after 2% turnover instead of the default 20%. These tables turn over completely many times an hour.
- **`autovacuum_vacuum_insert_scale_factor = 0.02`** (PG 13+): insert-heavy churn doesn't trigger regular vacuums on the standard scale factor; this one does, and it's what sets visibility-map bits for index-only scans and freezes tuples ahead of wraparound.
- **`autovacuum_vacuum_cost_limit = 2000`**: lets autovacuum work faster on these specific tables without raising the global cost limit.

## Expiration sweeper

Run every few seconds from a background worker (Solid Queue recurring job, or similar):

```sql
WITH victims AS (
  SELECT shop_id, item_id, location_id, reservation_id, unit_id
  FROM reserved_quantities
  WHERE expires_at < now()
  ORDER BY expires_at
  LIMIT 1000
  FOR UPDATE SKIP LOCKED
)
DELETE FROM reserved_quantities r
USING victims v
WHERE r.shop_id        = v.shop_id
  AND r.item_id        = v.item_id
  AND r.location_id    = v.location_id
  AND r.reservation_id = v.reservation_id
  AND r.unit_id        = v.unit_id;
```

Notes:

- **`LIMIT 1000` inside an inner `SELECT`.** PostgreSQL doesn't accept `LIMIT` directly on `DELETE`; you have to pick the victims with a subquery first.
- **`FOR UPDATE SKIP LOCKED` on the inner select** makes concurrent sweepers (and concurrent claims for the same `reservation_id`) safe — each picks a disjoint batch.
- **Loop in the app** until the affected-row count is less than the limit, so big backlogs drain.
- **The sweeper does not insert back into `reservation_units`.** It just deletes; replenishment naturally refills the pool from the ledger on the next short reserve. This keeps the sweeper out of the lock-ordering chain that reserve and replenishment participate in.

## Partitioning

If a single tenant dominates volume, hash-partition by `shop_id`:

```sql
CREATE TABLE reservation_units (
  ...
) PARTITION BY HASH (shop_id);

CREATE TABLE reservation_units_p0 PARTITION OF reservation_units
  FOR VALUES WITH (modulus 16, remainder 0) WITH (fillfactor = 70);
-- ... 15 more
```

16 partitions is a reasonable start. Per-partition autovacuum keeps maintenance bounded even when one tenant pushes huge volume.

Don't partition by time (`expires_at`, `available_since`) — the working set is "current," not historical, so range partitioning would churn partitions without benefit.

## Inventory ledger

Treated as existing. The replenisher reads it to learn how many units are unreserved and unclaimed; claim writes a negative-delta row to it. Its exact shape is orthogonal to this skill — append-only with a materialized current-quantity view is the usual pattern, but anything that gives a consistent read of "available units for `(item, location)`" works.
