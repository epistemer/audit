# Status

## 2026-12-11

- Wrote the package for neozp#25 from the issue and the design in neozp
  ADR 0003: `Record` in the caller's `pgx.Tx`, `Schema` with append-only
  triggers, personal fields as a keyed hash, reading by subject and by
  actor. Tested against PostgreSQL 16 (commit and rollback, the triggers,
  hashing, pages, the clock, refusals).
- epistemer chose a new package, locked as drafted (ADR 0003 Q1, Q2), and
  created this repository.
- Next: `v0.1.0`, then the first app moves its own audit table onto it.
