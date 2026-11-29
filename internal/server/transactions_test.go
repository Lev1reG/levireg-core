package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Lev1reG/levireg-core/internal/auth"
)

const txPath = "/api/v1/budget/transactions"

type transaction struct {
	ID       string   `json:"id"`
	Category category `json:"category"`
	Amount   int64    `json:"amount"`
	Date     string   `json:"date"`
	Note     *string  `json:"note"`
}

func (e *testEnv) newTx(token string, body map[string]any) transaction {
	e.t.Helper()
	r := e.do("POST", txPath, token, body)
	want(e.t, r, 201, "ok")
	var tx transaction
	if err := json.Unmarshal(r.Data, &tx); err != nil {
		e.t.Fatal(err)
	}
	return tx
}

func (e *testEnv) listTx(token, query string) (resp, []transaction, int) {
	e.t.Helper()
	r := e.do("GET", txPath+query, token, nil)
	var l struct {
		Data []transaction `json:"data"`
		Meta struct{ Total int }
	}
	_ = json.Unmarshal(r.Raw, &l)
	return r, l.Data, l.Meta.Total
}

func TestTransactionsRequireSession(t *testing.T) {
	e := newEnv(t)
	for _, m := range []string{"GET", "POST"} {
		want(t, e.do(m, txPath, "", nil), 401, "unauthorized")
	}
	for _, m := range []string{"PATCH", "DELETE"} {
		want(t, e.do(m, txPath+"/x", "", nil), 401, "unauthorized")
	}
}

func TestTransactionCRUD(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	tok := e.token("alice")
	food := e.newCategory(tok, "Makan", "expense")
	pay := e.newCategory(tok, "Gaji", "income")

	tx := e.newTx(tok, map[string]any{"category_id": food.ID, "amount": 15000, "date": "2026-11-03", "note": "  bakso "})
	if tx.Amount != 15000 || tx.Date != "2026-11-03" || tx.Note == nil || *tx.Note != "bakso" ||
		tx.Category != food {
		t.Fatalf("bad transaction %+v", tx)
	}

	// Omitted date defaults to today in Jakarta; no note is null.
	today := time.Now().In(time.FixedZone("WIB", 7*3600)).Format(time.DateOnly)
	d := e.newTx(tok, map[string]any{"category_id": food.ID, "amount": 1})
	if d.Date != today || d.Note != nil {
		t.Fatalf("defaults: %+v, want date %s", d, today)
	}
	e.newTx(tok, map[string]any{"category_id": food.ID, "amount": 999999999999, "date": "2099-01-01"})

	// Partial update; move to the other Direction; blank note clears.
	r := e.do("PATCH", txPath+"/"+tx.ID, tok, map[string]any{"category_id": pay.ID, "note": ""})
	want(t, r, 200, "ok")
	var got transaction
	_ = json.Unmarshal(r.Data, &got)
	if got.Category != pay || got.Amount != 15000 || got.Note != nil || got.Date != "2026-11-03" {
		t.Fatalf("patched %+v", got)
	}
	want(t, e.do("PATCH", txPath+"/"+tx.ID, tok, map[string]any{"amount": 20, "date": "2026-12-01"}), 200, "ok")

	want(t, e.do("DELETE", txPath+"/"+tx.ID, tok, nil), 200, "ok")
	want(t, e.do("DELETE", txPath+"/"+tx.ID, tok, nil), 404, "transaction_not_found")
}

func TestTransactionValidation(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	e.seed("bob", auth.RoleMember, true)
	tok := e.token("alice")
	food := e.newCategory(tok, "Makan", "expense")
	theirs := e.newCategory(e.token("bob"), "Makan", "expense")
	tx := e.newTx(tok, map[string]any{"category_id": food.ID, "amount": 5})

	cases := map[string]map[string]any{
		"amount":        {"category_id": food.ID, "amount": 0},
		"amount ":       {"category_id": food.ID, "amount": -5},
		"amount  ":      {"category_id": food.ID, "amount": 1.5},
		"amount   ":     {"category_id": food.ID, "amount": 1000000000000},
		"note":          {"category_id": food.ID, "amount": 1, "note": strings.Repeat("x", 256)},
		"date":          {"category_id": food.ID, "amount": 1, "date": "2026-13-01"},
		"category_id":   {"category_id": theirs.ID, "amount": 1},
		"category_id ":  {"category_id": "00000000-0000-4000-8000-000000000000", "amount": 1},
		"category_id  ": {"amount": 1},
	}
	for field, b := range cases {
		field = strings.TrimSpace(field)
		r := e.do("POST", txPath, tok, b)
		want(t, r, 422, "validation_failed")
		if r.Errors[field] == "" {
			t.Fatalf("%v: errors = %v, want %s", b, r.Errors, field)
		}
		if field != "category_id" || b["category_id"] != nil { // PATCH has no required fields
			r = e.do("PATCH", txPath+"/"+tx.ID, tok, b)
			want(t, r, 422, "validation_failed")
		}
	}
	e.newTx(tok, map[string]any{"category_id": food.ID, "amount": 1, "note": strings.Repeat("é", 255)})
	want(t, e.do("POST", txPath, tok, "nope"), 400, "bad_request")
}

func TestTransactionIsolation(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	e.seed("bob", auth.RoleMember, true)
	at, bt := e.token("alice"), e.token("bob")
	tx := e.newTx(at, map[string]any{"category_id": e.newCategory(at, "Makan", "expense").ID, "amount": 7, "date": "2026-11-01"})

	path := txPath + "/" + tx.ID
	want(t, e.do("PATCH", path, bt, map[string]any{"amount": 1}), 404, "transaction_not_found")
	want(t, e.do("DELETE", path, bt, nil), 404, "transaction_not_found")
	want(t, e.do("PATCH", txPath+"/not-a-uuid", at, map[string]any{"amount": 1}), 404, "transaction_not_found")
	want(t, e.do("DELETE", txPath+"/not-a-uuid", at, nil), 404, "transaction_not_found")
	want(t, e.do("DELETE", txPath+"/00000000-0000-4000-8000-000000000000", at, nil), 404, "transaction_not_found")

	if _, got, total := e.listTx(bt, "?month=2026-11"); len(got) != 0 || total != 0 {
		t.Fatalf("bob sees %v", got)
	}
	if _, got, total := e.listTx(bt, "?date=2026-11-01"); len(got) != 0 || total != 0 {
		t.Fatalf("bob sees %v by date", got)
	}
	if _, got, _ := e.listTx(at, "?month=2026-11"); len(got) != 1 || got[0].Amount != 7 {
		t.Fatalf("alice's transaction changed: %+v", got)
	}
}

func TestListTransactions(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	tok := e.token("alice")
	food := e.newCategory(tok, "Makan", "expense")
	pay := e.newCategory(tok, "Gaji", "income")
	add := func(c category, date string, amount int) transaction {
		return e.newTx(tok, map[string]any{"category_id": c.ID, "amount": amount, "date": date})
	}
	add(food, "2026-10-31", 1) // outside
	add(food, "2026-12-01", 2) // outside
	a := add(food, "2026-11-01", 3)
	b := add(pay, "2026-11-30", 4)
	c := add(food, "2026-11-30", 5) // same date as b, created later: first
	d := add(food, "2026-11-15", 6)

	_, got, total := e.listTx(tok, "?month=2026-11")
	order := []string{c.ID, b.ID, d.ID, a.ID}
	if total != 4 || len(got) != 4 {
		t.Fatalf("total=%d got=%d", total, len(got))
	}
	for i, id := range order {
		if got[i].ID != id {
			t.Fatalf("position %d = %s, want %s", i, got[i].ID, id)
		}
	}

	_, got, total = e.listTx(tok, "?month=2026-11&category_id="+pay.ID)
	if total != 1 || len(got) != 1 || got[0].ID != b.ID {
		t.Fatalf("category filter: total=%d %v", total, got)
	}
	_, got, total = e.listTx(tok, "?month=2026-11&per_page=3&page=2")
	if total != 4 || len(got) != 1 || got[0].ID != a.ID {
		t.Fatalf("page 2: total=%d %v", total, got)
	}
	r, got, total := e.listTx(tok, "?month=2026-11&page=9")
	if r.Status != 200 || total != 4 || len(got) != 0 || !strings.Contains(string(r.Raw), `"data":[]`) {
		t.Fatalf("past end: %d total=%d %s", r.Status, total, r.Raw)
	}

	for _, q := range []string{"", "?month=2026-1", "?month=2026-13", "?month=nope", "?month=2026-11&date=2026-11-30"} {
		r := e.do("GET", txPath+q, tok, nil)
		want(t, r, 422, "validation_failed")
		if r.Errors["month"] == "" {
			t.Fatalf("%q: errors = %v", q, r.Errors)
		}
	}
	for _, q := range []string{"?date=2026-02-30", "?date=2026-1-05", "?date=nope", "?date=2026-11", "?date="} {
		r := e.do("GET", txPath+q, tok, nil)
		want(t, r, 422, "validation_failed")
		if r.Errors["date"] == "" {
			t.Fatalf("%q: errors = %v", q, r.Errors)
		}
	}

	// date narrows to one day, same order, filters and pagination as month.
	e2 := add(pay, "2026-11-30", 8)
	_, got, total = e.listTx(tok, "?date=2026-11-30")
	if total != 3 || len(got) != 3 || got[0].ID != e2.ID || got[1].ID != c.ID || got[2].ID != b.ID {
		t.Fatalf("date: total=%d %+v", total, got)
	}
	_, got, total = e.listTx(tok, "?date=2026-11-30&category_id="+pay.ID)
	if total != 2 || len(got) != 2 || got[0].ID != e2.ID || got[1].ID != b.ID {
		t.Fatalf("date+category: total=%d %+v", total, got)
	}
	_, got, total = e.listTx(tok, "?date=2026-11-30&per_page=2&page=2")
	if total != 3 || len(got) != 1 || got[0].ID != b.ID {
		t.Fatalf("date page 2: total=%d %+v", total, got)
	}
	r, got, total = e.listTx(tok, "?date=2026-11-20")
	if r.Status != 200 || total != 0 || len(got) != 0 || !strings.Contains(string(r.Raw), `"data":[]`) {
		t.Fatalf("empty day: %d %s", r.Status, r.Raw)
	}
	want(t, e.do("GET", txPath+"?month=2026-11&category_id=x", tok, nil), 422, "validation_failed")
	if _, got, total := e.listTx(tok, "?month=2026-11&category_id=00000000-0000-4000-8000-000000000000"); len(got) != 0 || total != 0 {
		t.Fatalf("unknown category filter: %v", got)
	}
}

func TestCategoryInUse(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	tok := e.token("alice")
	cat := e.newCategory(tok, "Makan", "expense")
	tx := e.newTx(tok, map[string]any{"category_id": cat.ID, "amount": 1})
	path := catPath + "/" + cat.ID

	want(t, e.do("DELETE", path, tok, nil), 409, "category_in_use")
	want(t, e.do("PATCH", path, tok, map[string]string{"direction": "income"}), 409, "category_in_use")
	want(t, e.do("PATCH", path, tok, map[string]string{"name": "Jajan", "direction": "expense"}), 200, "ok") // same Direction

	want(t, e.do("DELETE", txPath+"/"+tx.ID, tok, nil), 200, "ok")
	want(t, e.do("PATCH", path, tok, map[string]string{"direction": "income"}), 200, "ok")
	want(t, e.do("DELETE", path, tok, nil), 200, "ok")
}

func TestDeleteUserRemovesTransactions(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	tok := e.token("alice")
	e.newTx(tok, map[string]any{"category_id": e.newCategory(tok, "Makan", "expense").ID, "amount": 1})
	if _, err := e.pool.Exec(t.Context(), "DELETE FROM auth.users WHERE username = 'alice'"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.pool.QueryRow(t.Context(), "SELECT count(*) FROM budget.transactions").Scan(&n); err != nil || n != 0 {
		t.Fatalf("count = %d, err = %v", n, err)
	}
}
