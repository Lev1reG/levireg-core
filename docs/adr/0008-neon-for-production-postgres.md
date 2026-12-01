# Neon for production Postgres, not Postgres on the VPS

Production uses Neon managed Postgres (region `ap-southeast-1`, next to the VPS) instead of a Postgres container in the VPS compose stack. The VPS has 2 GB RAM shared with the API and Caddy, and self-hosting would also mean owning backups, upgrades, and disk growth; Neon gives point-in-time restore and handles those. Locally and in CI we still run `postgres:17` from `compose.yaml` and a service container, because the tests truncate tables and must never reach Neon.

The API and the `migrate` service both use Neon's **direct** connection string, not the `-pooler` one: golang-migrate takes a session-level advisory lock that PgBouncer transaction mode does not keep, and the API is one long-running process with its own `pgxpool`, so it gains nothing from an external pooler.

## Consequences

- On the free tier the compute scales to zero after about 5 idle minutes; the first request after that waits roughly 0.5–1 s for a cold start. Accepted; no keep-alive pings, which would burn compute hours.
- Every query is a network round-trip to Neon, so the VPS and the Neon project must stay in the same region.
- Revisit if the free tier's limits are hit or latency matters more than operating effort.
