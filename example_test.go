package audit_test

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/epistemer/audit"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Cents is an amount in the shop's currency.
type Cents int64

func (c Cents) Text() string { return strconv.FormatInt(int64(c), 10) }

func ParseCents(s string) (Cents, error) {
	n, err := strconv.ParseInt(s, 10, 64)
	return Cents(n), err
}

// OrderState is where an order is.
type OrderState string

const (
	Open      OrderState = "open"
	Paid      OrderState = "paid"
	Closed    OrderState = "closed"
	Cancelled OrderState = "cancelled"
)

func (s OrderState) Text() string { return string(s) }

func ParseOrderState(s string) (OrderState, error) {
	switch st := OrderState(s); st {
	case Open, Paid, Closed, Cancelled:
		return st, nil
	}
	return "", fmt.Errorf("order state %q", s)
}

// The shop declares its kinds of actor, types of record, actions and the
// fields of its changes once.
var (
	Staff       = audit.DeclareActorKind("staff")
	Order       = audit.DeclareSubjectType("order")
	OrderCancel = audit.DeclareAction("order.cancel")

	Price = audit.DeclareField("price", Cents.Text, ParseCents)
	State = audit.DeclareField("state", OrderState.Text, ParseOrderState)
	Email = audit.DeclarePersonal("email")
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
	trail, err := audit.New(audit.WithPersonal("k1", key))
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
			Before:  []audit.Detail{State.Is(Paid)},
			After:   []audit.Detail{State.Is(Cancelled)},
			Reason:  "asked by the customer",
		})
	})

	history, more, _ := trail.BySubject(ctx, pool, order, audit.Page{Limit: 20})
	_, _ = history, more // the newest 20 lines, and the next page if any
}

// A page shows each detail as what it is, with no list of names of its own.
func ExampleDetail_Value() {
	for _, d := range []audit.Detail{Price.Is(50000), State.Is(Paid)} {
		switch v := d.Value().(type) {
		case Cents:
			fmt.Printf("%s: $%d.%02d\n", d.Name(), v/100, v%100)
		case OrderState:
			fmt.Printf("%s: the order is %s\n", d.Name(), v)
		default: // a hash, a name not declared, a text parse refuses
			fmt.Printf("%s: %s\n", d.Name(), d.Text())
		}
	}
	// Output:
	// price: $500.00
	// state: the order is paid
}
