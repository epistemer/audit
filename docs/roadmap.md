# Roadmap

| ✓ | Item | Done when |
|---|---|---|
| ☑ | Design | [neozp ADR 0003](https://github.com/epistemer/neozp/blob/main/docs/adr/0003-audit-trail.md) (2026-12-11) |
| ☑ | The package, tested against PostgreSQL 16 | the first pull request (2026-12-11) |
| ☑ | Interface locked | locked as drafted by epistemer (2026-12-11) |
| ☐ | `v0.1.0` | tagged after the lock |
| ☑ | Used by a real app | zaynpay deleted its stand-in audit table and records through this package (2026-12-11) |
| ☐ | Recorders of the second approval (neozp#24) and changes of power (neozp#30) | each package's recorder writes here through the app's adapter |
