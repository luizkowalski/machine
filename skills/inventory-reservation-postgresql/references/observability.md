# Observability — who is holding the connections?

The Shopify-specific lesson worth taking: the reservation system's throughput ceiling came from **other parts of the checkout path holding database connections too long**, not from the reservation queries. You can't fix that without per-caller attribution. This file is the PostgreSQL toolkit for that investigation, plus the metrics worth tracking for the reservation system itself.

## Tag every statement with the calling business process

Add a leading SQL comment identifying the caller. PostgreSQL preserves comments to the server, and `pg_stat_statements` keeps them when `pg_stat_statements.track = 'top'`.

```sql
/* app:checkout_completion */ SELECT ... FOR UPDATE SKIP LOCKED ...
/* app:cart_recalculation  */ SELECT line_items.* FROM ...
```

In Rails, `ActiveRecord::QueryLogs` handles this:

```ruby
# config/application.rb
config.active_record.query_log_tags_enabled = true
config.active_record.query_log_tags = [
  :application,
  { caller: ->(context) { Thread.current[:business_process] || context[:controller]&.controller_name } },
]
```

Then in controllers/jobs:

```ruby
Thread.current[:business_process] = "checkout_completion"
# ... work ...
Thread.current[:business_process] = nil
```

## Set `application_name` per worker role

`application_name` shows up in `pg_stat_activity`. Set it distinctly per role:

```
DATABASE_URL=...?application_name=switchboard-web-checkout
DATABASE_URL=...?application_name=switchboard-worker-replenish
```

Caveat with PgBouncer in transaction mode: server connections are shared across clients, and `application_name` per-client may not survive unless you configure it (see PgBouncer's `track_extra_parameters` or `application_name_add_host`). Inline `/* tag */` comments survive unconditionally — prefer them as the authoritative attribution channel.

## Reading the data

**Right now**, look at `pg_stat_activity`:

```sql
SELECT
  application_name,
  state,
  wait_event_type, wait_event,
  now() - xact_start  AS xact_age,
  now() - query_start AS query_age,
  substring(query, 1, 80) AS query
FROM pg_stat_activity
WHERE state <> 'idle'
ORDER BY xact_age DESC NULLS LAST
LIMIT 50;
```

Long `xact_age` with short `query_age` = a transaction holding a connection idle between statements. Classic "doing app work inside a transaction" smell.

**Aggregated over time**, use `pg_stat_statements` grouped by tag:

```sql
SELECT
  substring(query FROM '^/\* (app:[^ ]+) \*/') AS tag,
  sum(calls)           AS calls,
  sum(total_exec_time) AS total_ms,
  sum(total_exec_time) / sum(calls) AS mean_ms
FROM pg_stat_statements
WHERE query LIKE '/* app:%'
GROUP BY tag
ORDER BY total_ms DESC
LIMIT 20;
```

`pg_stat_statements` measures query time, not transaction-hold time, but heavy callers usually correlate.

**Connection-level**, use PgBouncer's admin console:

```
psql -h pgbouncer-host -p 6432 -U pgbouncer pgbouncer
pgbouncer=# SHOW POOLS;
```

`cl_waiting > 0` and rising `maxwait` mean clients are queuing for connections. That's the signal you're connection-bound, regardless of CPU.

## Metrics for the reservation system itself

Don't only instrument connections — track the reservation system directly:

- **Pool depth per `(item, location)`** — gauge. Alert when it sits below the low-water mark for sustained periods.
- **Replenishment rate** — counter. Spikes mean the background poller is falling behind.
- **Reserve-retry rate** — counter (inline replenishments triggered from the reserve path). High = your `LOW_WATER` is too aggressive.
- **`InsufficientStock` rate** — counter. Distinguish "truly out of stock" from "pool drained faster than replenishment."
- **Reserve latency** — histogram. Look at the P99 specifically; it'll spike if the pool empties.
- **Sweeper batch sizes** — gauge. If batches are always at `LIMIT`, you have a backlog.

A small Solid Queue periodic job that runs every 30s, computes these from the database, and emits to your metrics system is sufficient.

## What to look for

- **Long `idle in transaction` time.** Almost always application code doing non-DB work inside a transaction. Find it and break the transaction up.
- **One business process dominating connection-seconds.** That's where to invest first. It's often not the obvious one.
- **`cl_waiting` high with low server-side CPU.** Pool exhausted, not database exhausted. Fix is application-side: shorter transactions, tighter pool config, not more replicas or bigger instances.

## What to *not* do first

- Don't increase `max_connections` — PostgreSQL connections are heavyweight. Shorten transactions first.
- Don't move reads to replicas as a first move. Some reads belong there, but the reserve/replenish path **must** hit the primary; stale replica reads cause overselling.
- Don't tune the reserve query plan before ruling out connection saturation.

## Versioning notes

A few PG features that help here, with the version each landed in (don't confuse 18 with earlier versions):

- **`pg_stat_activity.query_id`** — PG 14. Enable with `compute_query_id = on`. Stable identifier you can join against `pg_stat_statements`.
- **`pg_stat_io`** — PG 16, expanded in 17 and 18. Breaks down I/O by backend type and context; useful for spotting when sweepers do more I/O than expected.
- **Per-backend I/O statistics** — PG 18 (`pg_stat_get_backend_io()`). Lets you attribute I/O to specific connections.
- **`uuidv7()`** — PG 18. Not observability, but worth noting since `unit_id` defaults to it.

None of these replace the tag-and-attribute pattern. They tighten the loop once you know where to look.
