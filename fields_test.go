package audit_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/epistemer/audit"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	Note   = audit.DeclareField("note", text, parseText)
	Weight = audit.DeclareField("weight", weight.text, parseWeight)
)

// weight's text gained a unit: a text without one is an older release's form,
// which parseWeight refuses.
type weight struct{ grams int }

func (w weight) text() string { return fmt.Sprintf("%dg", w.grams) }

func parseWeight(s string) (weight, error) {
	var w weight
	if !strings.HasSuffix(s, "g") {
		return weight{-1}, fmt.Errorf("weight %q has no unit", s)
	}
	_, err := fmt.Sscanf(s, "%dg", &w.grams)
	return w, err
}

// fakeTx keeps what Record hands the database, and fails if told to.
type fakeTx struct {
	pgx.Tx
	args []any
	fail bool
}

func (f *fakeTx) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	f.args = args
	if f.fail {
		return pgconn.CommandTag{}, fmt.Errorf("the database refused %s", args)
	}
	return pgconn.CommandTag{}, nil
}

func priceChange(before, after []audit.Detail) audit.Record {
	return audit.Record{Actor: Staff.Of("42"), Action: OrderCancel, Subject: Order.Of("7"), Before: before, After: after}
}

const (
	thePhone = "+15550100"
	// What v0.3.0 stored for thePhone under newTrail's key.
	thePhoneHash = "k1:SGIY3EOut7J9bskV9rqb0jP2tnOYzYdm0TVGLKFcHqs"
	// The bytes v0.3.0 handed the database for the map
	// {"state": "paid", "price": "50000", "phone": thePhone, "note": theNote}.
	theNote   = "<b>\"a\"&\u2028\n\\ \u00e9</b>"
	v030Bytes = "{\"note\":\"\\u003cb\\u003e\\\"a\\\"\\u0026\\u2028\\n\\\\ \u00e9\\u003c/b\\u003e\"," +
		"\"phone\":\"" + thePhoneHash + "\",\"price\":\"50000\",\"state\":\"paid\"}"
)

// A nil function is found when the app starts, named with its field, and
// declares nothing: the second time says the same.
func TestDeclareFieldNeedsItsFunctions(t *testing.T) {
	for range 2 {
		for want, declare := range map[string]func(){
			`"test.no.text": its text function is nil`:   func() { audit.DeclareField("test.no.text", nil, parseText) },
			`"test.no.parse": its parse function is nil`: func() { audit.DeclareField[string]("test.no.parse", text, nil) },
			`"price" is declared twice`:                  func() { audit.DeclareField("price", text, parseText) },
			`"Home Phone": byte 0`:                       func() { audit.DeclarePersonal("Home Phone") },
		} {
			func() {
				defer func() {
					if got := fmt.Sprint(recover()); !strings.Contains(got, "field "+want) {
						t.Errorf("panic %q, want one with %s", got, want)
					}
				}()
				declare()
			}()
		}
	}
}

// The columns get, byte for byte, what v0.3.0 gave them (recorded from a run
// of v0.3.0), whatever the order the details are given in.
func TestStoredAsBefore(t *testing.T) {
	trail := newTrail(t)
	all := []audit.Detail{State.Is(Paid), Phone.Is(thePhone), Price.Is(50000), Note.Is(theNote)}
	for _, c := range []struct {
		name string
		in   []audit.Detail
		want []byte
	}{
		{"every field", all, []byte(v030Bytes)},
		{"nil", nil, nil},
		{"empty", []audit.Detail{}, []byte("{}")},
	} {
		var tx fakeTx
		if err := trail.Record(t.Context(), &tx, priceChange(c.in, c.in)); err != nil {
			t.Fatal(c.name, err)
		}
		for i, side := range map[int]string{6: "before", 7: "after"} {
			got, ok := tx.args[i].([]byte)
			if !ok || !bytes.Equal(got, c.want) || (got == nil) != (c.want == nil) {
				t.Errorf("%s: %s = %q, want %q", c.name, side, got, c.want)
			}
		}
	}
	if all[0].Name() != "state" {
		t.Error("Record sorted the caller's slice")
	}
	if h, err := trail.Hash(thePhone); err != nil || h != thePhoneHash {
		t.Errorf("Hash = %q, %v; v0.3.0's is %q", h, err, thePhoneHash)
	}
}

// A line that v0.3.0 wrote, put in with raw SQL, reads back as its fields'
// types, and a new line for the same change leaves the same columns.
func TestLinesFromBefore(t *testing.T) {
	pool := database(t)
	ctx := t.Context()
	trail := newTrail(t)
	if _, err := pool.Exec(ctx, `insert into audit_trail
		(at, actor_kind, actor_id, action, subject_type, subject_id, before, after, reason)
		values (now(), 'staff', '42', 'order.cancel', 'order', '7', $1, $1, ''),
		       (now(), 'staff', '42', 'order.cancel', 'order', '7', null, '{}', '')`, []byte(v030Bytes)); err != nil {
		t.Fatal(err)
	}
	given := []audit.Detail{State.Is(Paid), Phone.Is(thePhone), Price.Is(50000), Note.Is(theNote)}
	err := inTx(t, pool, func(tx pgx.Tx) error {
		if err := trail.Record(ctx, tx, priceChange(given, given)); err != nil {
			return err
		}
		return trail.Record(ctx, tx, priceChange(nil, []audit.Detail{}))
	})
	if err != nil {
		t.Fatal(err)
	}

	var same int
	if err := pool.QueryRow(ctx, `select count(*) from audit_trail old join audit_trail new on new.id = old.id + 2
		where (to_jsonb(old) - 'id' - 'at')::text = (to_jsonb(new) - 'id' - 'at')::text
		and old.before::text is not distinct from new.before::text and old.after::text = new.after::text`).Scan(&same); err != nil || same != 2 {
		t.Fatalf("%d of the 2 new lines are stored as v0.3.0's, %v", same, err)
	}

	lines, _, err := trail.BySubject(ctx, pool, Order.Of("7"), audit.Page{})
	if err != nil || len(lines) != 4 {
		t.Fatalf("%d lines, %v", len(lines), err)
	}
	for i, l := range lines {
		if i%2 == 0 { // the nil and empty ones, newest first
			if l.Before != nil || l.After == nil || len(l.After) != 0 {
				t.Errorf("line %d: before %#v, after %#v; want nil and empty", l.ID, l.Before, l.After)
			}
			continue
		}
		for _, ds := range [][]audit.Detail{l.Before, l.After} {
			if len(ds) != 4 {
				t.Fatalf("line %d: %v", l.ID, ds)
			}
			for j, want := range []struct {
				name, text string
				value      any
			}{
				{"note", theNote, theNote},
				{"phone", thePhoneHash, thePhoneHash},
				{"price", "50000", Cents(50000)},
				{"state", "paid", Paid},
			} {
				if d := ds[j]; d.Name() != want.name || d.Text() != want.text || d.Value() != want.value {
					t.Errorf("line %d, detail %d = %s, %q, %#v; want %+v", l.ID, j, d.Name(), d.Text(), d.Value(), want)
				}
			}
		}
	}
}

// A value written and read back is the value given, and its Detail equals
// the one Is made. A text its declaration no longer reads, and a name not
// declared, read as their text and fail no page.
func TestValues(t *testing.T) {
	pool := database(t)
	ctx := t.Context()
	trail := newTrail(t)
	given := []audit.Detail{Balance.Is(""), Price.Is(-1), State.Is(Closed), Weight.Is(weight{250})}
	for _, d := range given {
		if d.Name() == "price" && (d.Text() != "-1" || d.Value() != any(Cents(-1))) {
			t.Errorf("price.Is(-1) = %q, %#v", d.Text(), d.Value())
		}
	}
	if err := inTx(t, pool, func(tx pgx.Tx) error { return trail.Record(ctx, tx, priceChange(given, nil)) }); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into audit_trail (at, actor_kind, action, subject_type, subject_id, before, after)
		values (now(), 'staff', 'order.cancel', 'order', '7',
			'{"weight": "250", "state": "on hold"}', '{"Old Name": "x", "price": "7", "city.code": "k1:x"}')`); err != nil {
		t.Fatal(err)
	}
	lines, _, err := trail.BySubject(ctx, pool, Order.Of("7"), audit.Page{})
	if err != nil || len(lines) != 2 {
		t.Fatalf("%d lines, %v", len(lines), err)
	}
	if !slices.Equal(lines[1].Before, given) {
		t.Errorf("read back %v, want %v", lines[1].Before, given)
	}
	for _, c := range []struct {
		got        audit.Detail
		name, text string
		value      any
	}{
		{lines[0].Before[0], "state", "on hold", "on hold"}, // a string, not an OrderState
		{lines[0].Before[1], "weight", "250", "250"},        // nor the weight{-1} that parse gave with its error
		{lines[0].After[0], "Old Name", "x", "x"},
		{lines[0].After[1], "city.code", "k1:x", "k1:x"},
		{lines[0].After[2], "price", "7", Cents(7)},
	} {
		if c.got.Name() != c.name || c.got.Text() != c.text || c.got.Value() != c.value {
			t.Errorf("%s: %q, %#v; want %q, %#v", c.got.Name(), c.got.Text(), c.got.Value(), c.text, c.value)
		}
	}

	// An app's own query reads what a Line has.
	rows, err := pool.Query(ctx, `select before, after from audit_trail order by id desc`)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; rows.Next(); i++ {
		var before, after map[string]string
		if err := rows.Scan(&before, &after); err != nil {
			t.Fatal(err)
		}
		if got := audit.StoredDetails(before); !reflect.DeepEqual(got, lines[i].Before) {
			t.Errorf("line %d: before %v, want %v", i, got, lines[i].Before)
		}
		if got := audit.StoredDetails(after); !reflect.DeepEqual(got, lines[i].After) {
			t.Errorf("line %d: after %#v, want %#v", i, got, lines[i].After)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	// The line can't be written again while it holds a name not declared.
	err = trail.Record(ctx, nil, lines[0].Record)
	if err == nil || !strings.Contains(err.Error(), `"Old Name" isn't declared`) {
		t.Errorf("Record of an undeclared field: %v", err)
	}
	if err := trail.Record(ctx, new(fakeTx), lines[1].Record); err != nil {
		t.Errorf("Record of a line read back: %v", err)
	}
}

// Record refuses these before it touches the database (its transaction is
// nil: using it would panic), and says which field without its text.
func TestDetailsRefused(t *testing.T) {
	trail := newTrail(t)
	const secret = "s3cret-value"
	var noField audit.Field[string]
	var noPrice audit.Field[Cents]
	for _, c := range []struct {
		name  string
		trail *audit.Trail
		ds    []audit.Detail
		want  string
	}{
		{"a zero Detail", trail, []audit.Detail{Price.Is(1), {}}, "[1] is a Detail that no declared field made"},
		{"a zero Field's", trail, []audit.Detail{noField.Is(secret)}, "[0] is a Detail that no declared field made"},
		{"a zero Field of another type's", trail, []audit.Detail{noPrice.Is(5)}, "[0] is a Detail that no declared field made"},
		{"a field twice", trail, []audit.Detail{Note.Is(secret), Price.Is(1), Note.Is("x")}, `the field "note" twice`},
		{"a personal field twice", trail, []audit.Detail{Phone.Is(secret), Phone.Is(secret)}, `the field "phone" twice`},
		{"a NUL", trail, []audit.Detail{Note.Is(secret + "\x00")}, `"note" holds a NUL byte`},
		{"not UTF-8", trail, []audit.Detail{Note.Is(secret + "\xff")}, `"note" isn't valid UTF-8`},
		{"a personal NUL", trail, []audit.Detail{Phone.Is(secret + "\x00")}, `"phone" holds a NUL byte`},
		{"personal, not UTF-8", trail, []audit.Detail{Phone.Is(secret + "\xff")}, `"phone" isn't valid UTF-8`},
		{"personal, no key", new(audit.Trail), []audit.Detail{Phone.Is(secret)}, `"phone" is personal`},
	} {
		for side, r := range map[string]audit.Record{"Before": priceChange(c.ds, nil), "After": priceChange(nil, c.ds)} {
			err := c.trail.Record(t.Context(), nil, r)
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), side) {
				t.Errorf("%s in %s: %v, want %q", c.name, side, err, c.want)
			}
			if err != nil && strings.Contains(err.Error(), secret) {
				t.Errorf("%s in %s: the error holds the value: %v", c.name, side, err)
			}
		}
	}
	if err := new(audit.Trail).Record(t.Context(), nil, priceChange(nil, []audit.Detail{Phone.Is("x")})); !errors.Is(err, audit.ErrNoKey) {
		t.Errorf("a personal field on a trail with no key: %v", err)
	}
	// One field in both sides is a change, not a repeat.
	if err := trail.Record(t.Context(), new(fakeTx), priceChange([]audit.Detail{Price.Is(1)}, []audit.Detail{Price.Is(2)})); err != nil {
		t.Error(err)
	}
}

// New refuses a trail with no key: this package's tests declare personal
// fields. internal/keyless tests a process that declares none.
func TestNewNeedsAKey(t *testing.T) {
	_, err := audit.New()
	if err == nil || !strings.Contains(err.Error(), "WithPersonal") || !strings.Contains(err.Error(), "email, phone") ||
		strings.Contains(err.Error(), "price") {
		t.Fatalf("New = %v; want an error naming the personal fields and no other", err)
	}
	if _, err := new(audit.Trail).Hash("x"); !errors.Is(err, audit.ErrNoKey) {
		t.Errorf("Hash without a key: %v", err)
	}
}

// A personal value shows in nothing that prints or encodes a Detail or a
// Record, nor in what the database is handed, nor in an error about it.
func TestPersonalNeverPrinted(t *testing.T) {
	const value = "555123987"
	trail := newTrail(t)
	d := Phone.Is(value)
	if d.Name() != "phone" || d.Text() != value || d.Value() != any(value) {
		t.Fatalf("the caller's own Detail holds %q, %v", d.Text(), d.Value())
	}
	r := priceChange([]audit.Detail{Price.Is(5), d}, []audit.Detail{d})
	hidden := struct{ r audit.Record }{r} // fmt calls no methods below an unexported field
	hiddenDetail := struct{ d audit.Detail }{d}

	var out strings.Builder
	// In hexadecimal too, as %x would print it.
	leaks := func(what string) {
		t.Helper()
		for _, form := range []string{value, fmt.Sprintf("%x", value), fmt.Sprintf("%X", value), fmt.Sprintf("% x", value)} {
			if strings.Contains(out.String(), form) {
				t.Errorf("%s shows the value: %s", what, out.String())
			}
		}
		out.Reset()
	}
	for _, v := range []any{d, &d, []audit.Detail{d}, map[string]audit.Detail{"x": d}, r, &r, audit.Line{Record: r}, hidden, &hidden, hiddenDetail} {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "% x", "%d", "%p", "%t", "%z", "%20v", "%.3s"} {
			fmt.Fprintf(&out, verb, v)
			leaks(fmt.Sprintf("%s of %T", verb, v))
		}
		fmt.Fprint(&out, v)
		leaks(fmt.Sprintf("Print of %T", v))
		for _, h := range []slog.Handler{slog.NewTextHandler(&out, nil), slog.NewJSONHandler(&out, nil)} {
			slog.New(h).Info("line", "v", v)
			leaks(fmt.Sprintf("%T of %T", h, v))
		}
		b, _ := json.Marshal(v)
		out.Write(b)
		leaks(fmt.Sprintf("JSON of %T", v))
	}

	tx := &fakeTx{fail: true}
	err := trail.Record(t.Context(), tx, r)
	if err == nil {
		t.Fatal("no error")
	}
	io.WriteString(&out, err.Error())
	leaks("a database error")
	fmt.Fprintf(&out, "%s", tx.args)
	if !strings.Contains(out.String(), "k1:") {
		t.Fatalf("the database wasn't handed a hash: %s", out.String())
	}
	leaks("what the database is handed")
}

func TestDetailPrints(t *testing.T) {
	for format, want := range map[string]string{
		"%v":  "[price:500 phone:(personal)]",
		"%+v": "[price:500 phone:(personal)]",
		"%q":  `["price:500" "phone:(personal)"]`,
		"%#v": `[]audit.Detail{audit.Detail{name:"price", text:"500"}, audit.Detail{name:"phone", text:"(personal)"}}`,
	} {
		if got := fmt.Sprintf(format, []audit.Detail{Price.Is(500), Phone.Is("1")}); got != want {
			t.Errorf("%s = %s, want %s", format, got, want)
		}
	}
	if got := fmt.Sprintf("%v", bothField.Is("x")); got != "test.both:x" {
		t.Errorf("%%v = %s", got)
	}
}

// What an app read with its own query has what a Line has: the values, sorted,
// and which of them are personal.
func TestStoredDetails(t *testing.T) {
	ds := audit.StoredDetails(map[string]string{"price": "7", "phone": "k1:x", "Old Name": "x"})
	if len(ds) != 3 || ds[0].Name() != "Old Name" || ds[1].Name() != "phone" || ds[2].Value() != any(Cents(7)) {
		t.Fatalf("details %v", ds)
	}
	for i, personal := range []bool{false, true, false} {
		if ds[i].Personal() != personal {
			t.Errorf("%s: personal is %v", ds[i].Name(), !personal)
		}
	}
	if !Phone.Is("555123987").Personal() || Price.Is(7).Personal() || (audit.Detail{}).Personal() {
		t.Error("a detail that Is made doesn't say whether it is personal")
	}
	if audit.StoredDetails(nil) != nil {
		t.Error("nothing stored gives details")
	}
	if ds := audit.StoredDetails(map[string]string{}); ds == nil || len(ds) != 0 {
		t.Errorf("an empty object gives %#v", ds)
	}
	// A stored name that isn't declared can't be recorded through it.
	if err := newTrail(t).Record(t.Context(), nil, priceChange(ds[:1], nil)); err == nil {
		t.Error("Record took a field that isn't declared")
	}
}
