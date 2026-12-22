# audit

neozp's audit trail: who did what to which record, when and why, with the
values before and after, written in the app's own PostgreSQL transaction.

- A line commits with the change it describes: a change that rolls back
  leaves no line, and one that commits always has one.
- The trail can only be added to. The package has no update or delete, and
  the table's triggers refuse one.
- A field that holds personal data is stored as a keyed hash, so the trail
  can be kept for longer than the personal data.
- Actions, kinds of actor and types of record are declared once as typed
  values, so a misspelled one is a compile error, and the declared ones
  can be listed at runtime (for a staff page's filter, say).
- The fields of a change are declared once too, each with the type it holds:
  a page that shows a line gets an amount or a state back, not a text.
- Lines are read by subject (a record's history), by actor (a person's
  recent actions), or across the whole trail through a filter (actor,
  subject, action, time range), newest first, in pages.

```go
var (
	Staff       = audit.DeclareActorKind("staff")
	Order       = audit.DeclareSubjectType("order")
	OrderCancel = audit.DeclareAction("order.cancel")

	State = audit.DeclareField("state", OrderState.Text, ParseOrderState)
	Email = audit.DeclarePersonal("email") // stored only as its hash
)

trail, err := audit.New(audit.WithPersonal("k1", key))

err = trail.Record(ctx, tx, audit.Record{
	Actor:   Staff.Of("42"),
	Action:  OrderCancel,
	Subject: Order.Of("7"),
	Before:  []audit.Detail{State.Is(Paid)},
	After:   []audit.Detail{State.Is(Cancelled)},
	Reason:  "asked by the customer",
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
