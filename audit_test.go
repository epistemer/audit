package audit_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/epistemer/audit"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// database returns a pool on a schema of its own holding audit.Schema. The
// tests need PostgreSQL: AUDIT_TEST_DSN names it, and without it they skip.
func database(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("AUDIT_TEST_DSN")
	if dsn == "" {
		t.Skip("AUDIT_TEST_DSN is not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	schema := fmt.Sprintf("audit_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "create schema "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c, err := pgx.Connect(context.Background(), dsn)
		if err == nil {
			c.Exec(context.Background(), "drop schema "+schema+" cascade")
			c.Close(context.Background())
		}
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, audit.Schema); err != nil {
		t.Fatal(err)
	}
	return pool
}

func inTx(t *testing.T, pool *pgxpool.Pool, f func(tx pgx.Tx) error) error {
	t.Helper()
	return pgx.BeginFunc(context.Background(), pool, f)
}

func count(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "select count(*) from audit_trail").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// newTrail is a Trail with a fixed key: the tests declare personal fields, so
// New refuses to make one without.
func newTrail(t *testing.T, opts ...audit.Option) *audit.Trail {
	t.Helper()
	trail, err := audit.New(append(opts, audit.WithPersonal("k1", bytes.Repeat([]byte{1}, 32)))...)
	if err != nil {
		t.Fatal(err)
	}
	return trail
}

// text and parseText make a field that holds its text as it is.
func text(s string) string { return s }

func parseText(s string) (string, error) { return s, nil }

// The toy shop's declared kinds of actor, types of record, actions and fields.
var (
	kJob           = audit.DeclareActorKind("job")
	kStaff         = Staff // declared in example_test.go
	kSystem        = audit.DeclareActorKind("system")
	kUser          = audit.DeclareActorKind("user")
	tA             = audit.DeclareSubjectType("a")
	tAccount       = audit.DeclareSubjectType("account")
	tOrder         = Order
	tSetting       = audit.DeclareSubjectType("setting")
	tSettings      = audit.DeclareSubjectType("settings")
	tStock         = audit.DeclareSubjectType("stock")
	tUser          = audit.DeclareSubjectType("user")
	aAB            = audit.DeclareAction("a.b")
	aAccountClose  = audit.DeclareAction("account.close")
	aProfileChange = audit.DeclareAction("profile.change")
	aAccountOpen   = audit.DeclareAction("account.open")
	aAccountTouch  = audit.DeclareAction("account.touch")
	aOrderOpen     = audit.DeclareAction("order.open")
	aOrderShip     = audit.DeclareAction("order.ship")
	aSettingChange = audit.DeclareAction("setting.change")
	aSettingRead   = audit.DeclareAction("setting.read")
	aStockCount    = audit.DeclareAction("stock.count")
	Balance        = audit.DeclareField("balance", text, parseText)
	City           = audit.DeclareField("city", text, parseText)
	Phone          = audit.DeclarePersonal("phone")
	accountSteps   = func() (steps []audit.Action) {
		for i := range 5 {
			steps = append(steps, audit.DeclareAction(fmt.Sprintf("account.step%d", i)))
		}
		return steps
	}()
)

var closeAccount = audit.Record{
	Actor:   kStaff.Of("42"),
	Action:  aAccountClose,
	Subject: tAccount.Of("7"),
	Before:  []audit.Detail{State.Is(Open), Balance.Is("10.50")},
	After:   []audit.Detail{State.Is(Closed), Balance.Is("0.00")},
	Reason:  "asked by the holder",
}

func TestCommitsWithTheChange(t *testing.T) {
	pool := database(t)
	ctx := context.Background()
	trail := newTrail(t)
	if err := inTx(t, pool, func(tx pgx.Tx) error { return trail.Record(ctx, tx, closeAccount) }); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool); n != 1 {
		t.Fatalf("after a commit: %d lines, want 1", n)
	}

	rolledBack := errors.New("the change failed")
	err := inTx(t, pool, func(tx pgx.Tx) error {
		if err := trail.Record(ctx, tx, closeAccount); err != nil {
			return err
		}
		return rolledBack
	})
	if !errors.Is(err, rolledBack) {
		t.Fatal(err)
	}
	if n := count(t, pool); n != 1 {
		t.Fatalf("after a rollback: %d lines, want still 1", n)
	}

	lines, next, err := trail.BySubject(ctx, pool, closeAccount.Subject, audit.Page{})
	if err != nil || next != nil || len(lines) != 1 {
		t.Fatalf("BySubject = %d lines, next %v, %v", len(lines), next, err)
	}
	got := lines[0]
	if got.Actor != closeAccount.Actor || got.Action != closeAccount.Action ||
		got.Subject != closeAccount.Subject || got.Reason != closeAccount.Reason ||
		!slices.Equal(got.Before, []audit.Detail{Balance.Is("10.50"), State.Is(Open)}) ||
		!slices.Equal(got.After, []audit.Detail{Balance.Is("0.00"), State.Is(Closed)}) || got.At.IsZero() {
		t.Fatalf("line = %+v", got)
	}
}

func TestAppendOnly(t *testing.T) {
	pool := database(t)
	ctx := context.Background()
	trail := newTrail(t)
	if err := inTx(t, pool, func(tx pgx.Tx) error { return trail.Record(ctx, tx, closeAccount) }); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"update audit_trail set reason = 'changed'",
		"delete from audit_trail",
		"truncate audit_trail",
	} {
		_, err := pool.Exec(ctx, sql)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "AU001" {
			t.Errorf("%s: %v, want SQLSTATE AU001", sql, err)
		}
	}
	if n := count(t, pool); n != 1 {
		t.Fatalf("%d lines, want 1", n)
	}
}

func TestPersonalFieldsAreHashed(t *testing.T) {
	pool := database(t)
	ctx := context.Background()
	key := make([]byte, 32)
	rand.Read(key)
	trail, err := audit.New(audit.WithPersonal("k1", key))
	if err != nil {
		t.Fatal(err)
	}
	r := audit.Record{
		Actor:   kUser.Of("u1"),
		Action:  aProfileChange,
		Subject: tUser.Of("u1"),
		Before:  []audit.Detail{Phone.Is("+15550100"), City.Is("Springfield")},
		After:   []audit.Detail{Phone.Is("+15550199"), City.Is("Springfield")},
	}
	if err := inTx(t, pool, func(tx pgx.Tx) error { return trail.Record(ctx, tx, r) }); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := pool.QueryRow(ctx, "select before::text || after::text from audit_trail").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "5550100") || strings.Contains(raw, "5550199") {
		t.Fatalf("a personal value is stored in the clear: %s", raw)
	}
	if !strings.Contains(raw, "Springfield") {
		t.Fatalf("a field that isn't personal was changed: %s", raw)
	}
	lines, _, err := trail.ByActor(ctx, pool, r.Actor, audit.Page{})
	if err != nil || len(lines) != 1 {
		t.Fatal(len(lines), err)
	}
	want, _ := trail.Hash("+15550100")
	phone := lines[0].Before[1]
	if phone.Name() != "phone" || phone.Text() != want || phone.Value() != any(want) || !strings.HasPrefix(want, "k1:") {
		t.Fatalf("before %s = %q, Hash = %q", phone.Name(), phone.Text(), want)
	}
	if other, _ := trail.Hash("+15550199"); other == want {
		t.Fatal("two values hash alike")
	}
	// Another key gives another hash: the hash depends on the key.
	key2 := bytes.Repeat([]byte{1}, 32)
	trail2, _ := audit.New(audit.WithPersonal("k2", key2))
	if h, _ := trail2.Hash("+15550100"); h == want || strings.TrimPrefix(h, "k2:") == strings.TrimPrefix(want, "k1:") {
		t.Fatal("the hash does not depend on the key")
	}
}

func TestPages(t *testing.T) {
	pool := database(t)
	ctx := context.Background()
	trail := newTrail(t)
	staff := kStaff.Of("1")
	other := kStaff.Of("2")
	acct := tAccount.Of("9")
	err := inTx(t, pool, func(tx pgx.Tx) error {
		for i := range 5 {
			r := audit.Record{Actor: staff, Action: accountSteps[i], Subject: acct}
			if err := trail.Record(ctx, tx, r); err != nil {
				return err
			}
		}
		return trail.Record(ctx, tx, audit.Record{Actor: other, Action: aAccountOpen, Subject: tAccount.Of("10")})
	})
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	p := &audit.Page{Limit: 2}
	for p != nil {
		var lines []audit.Line
		lines, p, err = trail.BySubject(ctx, pool, acct, *p)
		if err != nil {
			t.Fatal(err)
		}
		if len(lines) > 2 {
			t.Fatalf("a page of %d lines, limit 2", len(lines))
		}
		for _, l := range lines {
			actions = append(actions, l.Action.Name())
		}
	}
	if got := strings.Join(actions, " "); got != "account.step4 account.step3 account.step2 account.step1 account.step0" {
		t.Fatalf("pages = %s", got)
	}
	lines, next, err := trail.ByActor(ctx, pool, other, audit.Page{})
	if err != nil || next != nil || len(lines) != 1 || lines[0].Subject.ID != "10" {
		t.Fatalf("ByActor = %+v, %v, %v", lines, next, err)
	}
	// A transaction reads the trail it is writing.
	err = inTx(t, pool, func(tx pgx.Tx) error {
		lines, _, err := trail.ByActor(ctx, tx, staff, audit.Page{Limit: 1})
		if err == nil && len(lines) != 1 {
			err = fmt.Errorf("%d lines in a transaction", len(lines))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestClockAndEmptyValues(t *testing.T) {
	pool := database(t)
	ctx := context.Background()
	at := time.Date(2026, 3, 1, 9, 30, 0, 0, time.UTC)
	trail := newTrail(t, audit.WithClock(func() time.Time { return at }))
	opened := audit.Record{Actor: kSystem.Of(""), Action: aSettingRead, Subject: tSettings.Of("")}
	if err := inTx(t, pool, func(tx pgx.Tx) error { return trail.Record(ctx, tx, opened) }); err != nil {
		t.Fatal(err)
	}
	lines, _, err := trail.ByActor(ctx, pool, opened.Actor, audit.Page{})
	if err != nil || len(lines) != 1 {
		t.Fatal(len(lines), err)
	}
	l := lines[0]
	if !l.At.Equal(at) || l.Before != nil || l.After != nil || l.Actor.ID != "" || l.Subject.ID != "" {
		t.Fatalf("line = %+v", l)
	}
}

func TestRefusals(t *testing.T) {
	ctx := context.Background()
	trail := newTrail(t)
	for _, r := range []audit.Record{
		{Action: aAB, Subject: tA.Of("")},
		{Actor: kStaff.Of(""), Subject: tA.Of("")},
		{Actor: kStaff.Of(""), Action: aAB},
		{Actor: kStaff.Of(""), Action: aAB, Subject: tA.Of(""), Reason: "x\x00y"},
		{Actor: kStaff.Of(""), Action: aAB, Subject: tA.Of(""), After: []audit.Detail{City.Is("\xff")}},
		{Actor: kStaff.Of(""), Action: aAB, Subject: tA.Of(""), Before: []audit.Detail{City.Is("x\x00")}},
	} {
		// The record is refused before the transaction is used.
		if err := trail.Record(ctx, nil, r); err == nil {
			t.Errorf("%+v: no error", r)
		}
	}
	key := make([]byte, 32)
	for name, o := range map[string]audit.Option{
		"empty key id":    audit.WithPersonal("", key),
		"colon in key id": audit.WithPersonal("k:1", key),
		"NUL in key id":   audit.WithPersonal("k\x001", key),
		"bad UTF-8 id":    audit.WithPersonal("k\xff1", key),
		"short key":       audit.WithPersonal("k1", key[:31]),
		"no clock":        audit.WithClock(nil),
	} {
		// With a good key beside the bad option where it can be, so the
		// refusal is the option's own and not that of a missing key.
		opts := []audit.Option{o}
		if name == "no clock" {
			opts = append(opts, audit.WithPersonal("k1", key))
		}
		if _, err := audit.New(opts...); err == nil || strings.Contains(err.Error(), "needs WithPersonal") {
			t.Errorf("%s: New = %v", name, err)
		}
	}
	if _, err := audit.New(audit.WithPersonal("k1", key), audit.WithPersonal("k2", key)); err == nil {
		t.Error("New accepted WithPersonal twice")
	}
}

func TestPageLimitIsClamped(t *testing.T) {
	pool := database(t)
	ctx := context.Background()
	trail := newTrail(t)
	acct := tAccount.Of("1")
	err := inTx(t, pool, func(tx pgx.Tx) error {
		for range 502 {
			if err := trail.Record(ctx, tx, audit.Record{Actor: kSystem.Of(""), Action: aAccountTouch, Subject: acct}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ asked, got int }{{0, 50}, {-1, 50}, {1000, 500}, {7, 7}} {
		lines, next, err := trail.BySubject(ctx, pool, acct, audit.Page{Limit: c.asked})
		if err != nil || len(lines) != c.got || next == nil || next.Limit != c.got {
			t.Errorf("Limit %d: %d lines, next %+v, %v; want %d lines and the next page's Limit %d", c.asked, len(lines), next, err, c.got, c.got)
		}
	}
}

func TestList(t *testing.T) {
	pool := database(t)
	ctx := context.Background()
	day := time.Date(2026, 5, 4, 0, 0, 0, 0, time.UTC)
	var at time.Time
	trail := newTrail(t, audit.WithClock(func() time.Time { return at }))
	alice := kStaff.Of("1")
	bob := kStaff.Of("2")
	shop := kUser.Of("1")
	system := kSystem.Of("")
	// One line an hour from midnight, in this order (its index is its name).
	lines := []audit.Record{
		{Actor: alice, Action: aOrderOpen, Subject: tOrder.Of("1")},
		{Actor: bob, Action: aOrderShip, Subject: tOrder.Of("1")},
		{Actor: shop, Action: aOrderOpen, Subject: tOrder.Of("2")},
		{Actor: alice, Action: aStockCount, Subject: tStock.Of("1")},
		{Actor: system, Action: aSettingChange, Subject: tSetting.Of("")},
		{Actor: alice, Action: aOrderShip, Subject: tOrder.Of("2")},
	}
	err := inTx(t, pool, func(tx pgx.Tx) error {
		for i, r := range lines {
			at = day.Add(time.Duration(i) * time.Hour)
			r.Reason = fmt.Sprint(i)
			if err := trail.Record(ctx, tx, r); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// list walks every page of f, two lines a page, and names the lines.
	list := func(q audit.Querier, f audit.Filter) (string, error) {
		var names []string
		p := &audit.Page{Limit: 2}
		for p != nil {
			var got []audit.Line
			var err error
			got, p, err = trail.List(ctx, q, f, *p)
			if err != nil {
				return "", err
			}
			if len(got) > 2 {
				return "", fmt.Errorf("a page of %d lines, limit 2", len(got))
			}
			for _, l := range got {
				names = append(names, l.Reason)
			}
		}
		return strings.Join(names, " "), nil
	}
	for _, c := range []struct {
		name string
		f    audit.Filter
		want string
	}{
		{"everything", audit.Filter{}, "5 4 3 2 1 0"},
		{"one actor", audit.Filter{Actor: alice}, "5 3 0"},
		{"a kind of actor", audit.Filter{Actor: kStaff.Of("")}, "5 3 1 0"},
		{"the system", audit.Filter{Actor: system}, "4"},
		{"one subject", audit.Filter{Subject: tOrder.Of("2")}, "5 2"},
		{"a type of subject", audit.Filter{Subject: tOrder.Of("")}, "5 2 1 0"},
		{"an action", audit.Filter{Action: aOrderShip}, "5 1"},
		{"from", audit.Filter{From: day.Add(4 * time.Hour)}, "5 4"},
		{"until, not included", audit.Filter{Until: day.Add(2 * time.Hour)}, "1 0"},
		{"a range", audit.Filter{From: day.Add(time.Hour), Until: day.Add(4 * time.Hour)}, "3 2 1"},
		{"an empty range", audit.Filter{From: day.Add(time.Hour), Until: day.Add(time.Hour)}, ""},
		{"all at once", audit.Filter{
			Actor: alice, Subject: tOrder.Of(""), Action: aOrderShip,
			From: day.Add(time.Hour), Until: day.Add(24 * time.Hour),
		}, "5"},
		{"nothing matches", audit.Filter{Actor: kJob.Of("")}, ""},
	} {
		got, err := list(pool, c.f)
		if err != nil || got != c.want {
			t.Errorf("%s: lines %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	// A time in another zone is the same instant.
	cairo := time.FixedZone("UTC+2", 2*60*60)
	if got, err := list(pool, audit.Filter{From: day.Add(4 * time.Hour).In(cairo)}); err != nil || got != "5 4" {
		t.Errorf("From in another zone: %q, %v", got, err)
	}
	// A transaction reads the trail it is writing, and a refused filter
	// leaves it usable.
	err = inTx(t, pool, func(tx pgx.Tx) error {
		if _, _, err := trail.List(ctx, tx, audit.Filter{Actor: kStaff.Of("a\x00b")}, audit.Page{}); err == nil {
			return errors.New("a NUL in a filter was accepted")
		}
		got, err := list(tx, audit.Filter{Subject: tStock.Of("")})
		if err == nil && got != "3" {
			err = fmt.Errorf("in a transaction: %q", got)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// kinded is what github.com/epistemer/errors reads a kind from.
type kinded interface {
	error
	Kind() string
}

// A text that can't be stored is a mistake of whoever typed it, wherever it is, and says
// so to an app that answers by the kind of an error. What the app itself does wrong has
// no kind (zaynpay's issue #713).
func TestATextThatCantBeStoredIsInvalid(t *testing.T) {
	ctx, trail := t.Context(), newTrail(t)
	for name, bad := range map[string]string{"a NUL": "a\x00b", "not UTF-8": "a\xffb"} {
		for where, change := range map[string]func(*audit.Record){
			"the reason":     func(r *audit.Record) { r.Reason = bad },
			"the actor id":   func(r *audit.Record) { r.Actor.ID = bad },
			"the subject id": func(r *audit.Record) { r.Subject.ID = bad },
			"a detail":       func(r *audit.Record) { r.After = []audit.Detail{Note.Is(bad)} },
			"a personal one": func(r *audit.Record) { r.Before = []audit.Detail{Phone.Is(bad)} },
		} {
			r := closeAccount
			change(&r)
			err := trail.Record(ctx, nil, r)
			if k, ok := errors.AsType[kinded](err); !ok || k.Kind() != "invalid" {
				t.Errorf("%s in %s: %v has no kind", name, where, err)
			}
		}
		_, _, err := trail.List(ctx, nil, audit.Filter{Actor: kStaff.Of(bad)}, audit.Page{})
		if k, ok := errors.AsType[kinded](err); !ok || k.Kind() != "invalid" {
			t.Errorf("%s in a filter: %v has no kind", name, err)
		}
	}
	err := trail.Record(ctx, nil, audit.Record{})
	if _, ok := errors.AsType[kinded](err); err == nil || ok {
		t.Errorf("a record with nothing in it: %v", err)
	}
}

func TestListRefusals(t *testing.T) {
	ctx := context.Background()
	trail := newTrail(t)
	day := time.Date(2026, 5, 4, 0, 0, 0, 0, time.UTC)
	for name, f := range map[string]audit.Filter{
		"actor id without kind":     {Actor: audit.Actor{ID: "1"}},
		"subject id without type":   {Subject: audit.Subject{ID: "1"}},
		"range ends before starts":  {From: day, Until: day.Add(-time.Second)},
		"NUL in an actor id":        {Actor: kStaff.Of("1\x00")},
		"bad UTF-8 in a subject id": {Subject: tA.Of("\xff")},
	} {
		// The filter is refused before the querier is used.
		if _, _, err := trail.List(ctx, nil, f, audit.Page{}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// A line an older release wrote reads back with its names as stored,
// declared here or not, and filters by them; it declares nothing, and
// Record refuses to write such a name again, before it touches tx.
func TestLinesWithUndeclaredNames(t *testing.T) {
	pool := database(t)
	ctx := context.Background()
	trail := newTrail(t)
	if _, err := pool.Exec(ctx, `insert into audit_trail (at, actor_kind, actor_id, action, subject_type, subject_id, reason)
		values (now(), 'Legacy Staff', '1', 'order.retired', 'Old Order', '7', '')`); err != nil {
		t.Fatal(err)
	}
	if err := inTx(t, pool, func(tx pgx.Tx) error { return trail.Record(ctx, tx, closeAccount) }); err != nil {
		t.Fatal(err)
	}
	lines, _, err := trail.List(ctx, pool, audit.Filter{}, audit.Page{})
	if err != nil || len(lines) != 2 {
		t.Fatalf("List = %d lines, %v", len(lines), err)
	}
	old := lines[1]
	if old.Actor.Kind.Name() != "Legacy Staff" || old.Action.String() != "order.retired" ||
		old.Subject.Type.Name() != "Old Order" || old.Actor.Kind.IsZero() || old.Action.IsZero() || old.Subject.Type.IsZero() {
		t.Fatalf("line = %+v", old)
	}
	b, err := json.Marshal(old)
	if err != nil || !strings.Contains(string(b), `"Kind":"Legacy Staff"`) ||
		!strings.Contains(string(b), `"Action":"order.retired"`) || !strings.Contains(string(b), `"Type":"Old Order"`) {
		t.Fatalf("JSON = %s, %v", b, err)
	}
	one := func(name string, got []audit.Line, err error) {
		t.Helper()
		if err != nil || len(got) != 1 || got[0].ID != old.ID {
			t.Errorf("%s = %+v, %v", name, got, err)
		}
	}
	got, _, err := trail.List(ctx, pool, audit.Filter{Action: old.Action}, audit.Page{})
	one("List by its action", got, err)
	got, _, err = trail.ByActor(ctx, pool, old.Actor, audit.Page{})
	one("ByActor", got, err)
	got, _, err = trail.BySubject(ctx, pool, old.Subject, audit.Page{})
	one("BySubject", got, err)
	if _, ok := audit.LookupAction("order.retired"); ok {
		t.Error("reading a line declared its action")
	}

	for name, change := range map[string]func(*audit.Record){
		"all three":    func(r *audit.Record) { *r = old.Record },
		"actor kind":   func(r *audit.Record) { r.Actor = old.Actor },
		"action":       func(r *audit.Record) { r.Action = old.Action },
		"subject type": func(r *audit.Record) { r.Subject = old.Subject },
	} {
		r := closeAccount
		change(&r)
		// A nil transaction: a refusal after it is used would panic.
		if err := trail.Record(ctx, nil, r); err == nil || !strings.Contains(err.Error(), "isn't declared") {
			t.Errorf("Record with an undeclared %s: %v", name, err)
		}
	}
	// A line whose names are declared can be written again.
	if err := inTx(t, pool, func(tx pgx.Tx) error { return trail.Record(ctx, tx, lines[0].Record) }); err != nil {
		t.Errorf("Record of a line read back: %v", err)
	}
}
