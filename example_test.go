package audit_test

import (
	"context"
	"os"

	"github.com/epistemer/audit"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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

	account := audit.Subject{Type: "account", ID: "7"}
	_ = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "update account set state = 'closed' where id = 7"); err != nil {
			return err
		}
		return trail.Record(ctx, tx, audit.Record{
			Actor:   audit.Actor{Kind: "staff", ID: "42"},
			Action:  "account.close",
			Subject: account,
			Before:  map[string]string{"state": "open"},
			After:   map[string]string{"state": "closed"},
			Reason:  "asked by the holder",
		})
	})

	history, more, _ := trail.BySubject(ctx, pool, account, audit.Page{Limit: 20})
	_, _ = history, more // the newest 20 lines, and the next page if any
}
