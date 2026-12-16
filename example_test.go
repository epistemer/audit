package audit_test

import (
	"context"
	"os"

	"github.com/epistemer/audit"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The shop declares its kinds of actor, types of record and actions once.
var (
	Staff       = audit.DeclareActorKind("staff")
	Order       = audit.DeclareSubjectType("order")
	OrderCancel = audit.DeclareAction("order.cancel")
)

// An app writes a line in the transaction that makes the change, and reads
// a record's history for a staff page.
func Example() {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return
	}
	defer pool.Close()
	key := []byte(os.Getenv("AUDIT_KEY")) // a cfgx Secret, at least 32 bytes
	trail, err := audit.New(audit.WithPersonal("k1", key, "email"))
	if err != nil {
		return
	}

	order := Order.Of("7")
	_ = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "update shop_order set state = 'cancelled' where id = 7"); err != nil {
			return err
		}
		return trail.Record(ctx, tx, audit.Record{
			Actor:   Staff.Of("42"),
			Action:  OrderCancel,
			Subject: order,
			Before:  map[string]string{"state": "paid"},
			After:   map[string]string{"state": "cancelled"},
			Reason:  "asked by the customer",
		})
	})

	history, more, _ := trail.BySubject(ctx, pool, order, audit.Page{Limit: 20})
	_, _ = history, more // the newest 20 lines, and the next page if any
}
