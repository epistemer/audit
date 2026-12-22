// Package keyless tests an app that declares no personal field. Declarations
// are one set per process and audit's own tests declare personal fields, so
// this needs a test binary of its own. Declare no personal field here.
package keyless

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/epistemer/audit"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	staff  = audit.DeclareActorKind("staff")
	order  = audit.DeclareSubjectType("order")
	rename = audit.DeclareAction("order.rename")
	title  = audit.DeclareField("title", func(s string) string { return s }, func(s string) (string, error) { return s, nil })
)

type fakeTx struct {
	pgx.Tx
	after []byte
}

func (f *fakeTx) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	f.after, _ = args[7].([]byte)
	return pgconn.CommandTag{}, nil
}

func TestNoPersonalField(t *testing.T) {
	trail, err := audit.New()
	if err != nil {
		t.Fatalf("New without a personal field: %v", err)
	}
	var tx fakeTx
	err = trail.Record(t.Context(), &tx, audit.Record{Actor: staff.Of("1"), Action: rename, Subject: order.Of("7"),
		After: []audit.Detail{title.Is("lamp")}})
	if err != nil || string(tx.after) != `{"title":"lamp"}` {
		t.Errorf("Record stored %s, %v", tx.after, err)
	}
	if _, err := trail.Hash("x"); !errors.Is(err, audit.ErrNoKey) {
		t.Errorf("Hash without a key: %v", err)
	}

	// A key with nothing to hash is taken: Hash still finds old lines.
	trail, err = audit.New(audit.WithPersonal("k1", bytes.Repeat([]byte{1}, 32)))
	if err != nil {
		t.Fatalf("New with a key and no personal field: %v", err)
	}
	if h, err := trail.Hash("x"); err != nil || !strings.HasPrefix(h, "k1:") {
		t.Errorf("Hash = %q, %v", h, err)
	}
}
