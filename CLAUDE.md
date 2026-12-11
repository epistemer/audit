# audit

neozp's audit trail, written in the app's PostgreSQL transaction.

- Read [docs/interface.md](docs/interface.md) and the newest entry of
  [docs/status.md](docs/status.md). The design is neozp ADR 0003.
- Additive API (a new function, option or field that changes nothing an app
  already uses) is this package's call, recorded in interface §3; epistemer
  can overturn it (neozp D19). Breaking changes and the lock are epistemer's.
- Never weaken a guarantee of interface §2 without a test that fails first.
  Never log or store a personal-data key, and never store a personal field
  in the clear.
- This repository is public: examples and tests use a toy shop, never an
  app's private names.
- Every working session adds an entry to docs/status.md.
