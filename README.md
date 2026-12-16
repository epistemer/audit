# audit

neozp's audit trail: who did what to which record, when and why, with the
values before and after, written in the app's own PostgreSQL transaction.

- A line commits with the change it describes: a change that rolls back
  leaves no line, and one that commits always has one.
- The trail can only be added to. The package has no update or delete, and
  the table's triggers refuse one.
- A field that holds personal data is stored as a keyed hash, so the trail
  can be kept for longer than the personal data.
- Lines are read by subject (a record's history), by actor (a person's
  recent actions), or across the whole trail through a filter (actor,
  subject, action, time range), newest first, in pages.

```go
trail, err := audit.New(audit.WithPersonal("k1", key, "email", "phone"))

err = trail.Record(ctx, tx, audit.Record{
	Actor:   audit.Actor{Kind: "staff", ID: "42"},
	Action:  "account.close",
	Subject: audit.Subject{Type: "account", ID: "7"},
	Before:  map[string]string{"state": "open"},
	After:   map[string]string{"state": "closed"},
	Reason:  "asked by the holder",
})
```

The app puts `audit.Schema` in a migration of its own (neozp D17) and revokes
`UPDATE`, `DELETE` and `TRUNCATE` on `audit_trail` from the role it connects
as.

The design is [neozp ADR 0003](https://github.com/epistemer/neozp/blob/main/docs/adr/0003-audit-trail.md);
the contract is [docs/interface.md](docs/interface.md).

## Testing

The tests need PostgreSQL. `AUDIT_TEST_DSN` names a database in which they
may create and drop schemas; without it they skip.

```sh
AUDIT_TEST_DSN=postgres://user:pass@127.0.0.1:5432/db?sslmode=disable go test -race ./...
```
