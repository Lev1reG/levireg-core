package server

import (
	"encoding/json"
	"testing"

	"github.com/Lev1reG/levireg-core/internal/auth"
)

const summaryPath = "/api/v1/budget/summary"

type summaryLine struct {
	Category category `json:"category"`
	Total    int64    `json:"total"`
}

type summary struct {
	Month        string        `json:"month"`
	TotalIncome  int64         `json:"total_income"`
	TotalExpense int64         `json:"total_expense"`
	Net          int64         `json:"net"`
	Income       []summaryLine `json:"income"`
	Expense      []summaryLine `json:"expense"`
	Daily        []dailyTotal  `json:"daily"`
	Wallets      []walletTotal `json:"wallets"`
}

type walletTotal struct {
	Wallet       struct{ ID, Name string } `json:"wallet"`
	TotalIncome  int64                     `json:"total_income"`
	TotalExpense int64                     `json:"total_expense"`
	Net          int64                     `json:"net"`
}

type dailyTotal struct {
	Date         string `json:"date"`
	TotalIncome  int64  `json:"total_income"`
	TotalExpense int64  `json:"total_expense"`
	Net          int64  `json:"net"`
}

func (e *testEnv) summary(token, month string) summary {
	e.t.Helper()
	r := e.do("GET", summaryPath+"?month="+month, token, nil)
	want(e.t, r, 200, "ok")
	var s summary
	if err := json.Unmarshal(r.Data, &s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

func TestSummaryRequiresSessionAndMonth(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	want(t, e.do("GET", summaryPath+"?month=2026-11", "", nil), 401, "unauthorized")
	tok := e.token("alice")
	for _, q := range []string{"", "?month=", "?month=2026-13", "?month=nope", "?month=2026-1", "?month=2026-11-01"} {
		r := e.do("GET", summaryPath+q, tok, nil)
		want(t, r, 422, "validation_failed")
		if r.Errors["month"] == "" {
			t.Fatalf("%q: errors = %v", q, r.Errors)
		}
	}
}

func TestMonthlySummary(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	e.seed("bob", auth.RoleMember, true)
	tok, bt := e.token("alice"), e.token("bob")
	food := e.newCategory(tok, "Makan", "expense")
	fun := e.newCategory(tok, "Hiburan", "expense")
	pay := e.newCategory(tok, "Gaji", "income")
	e.newCategory(tok, "Unused", "income")

	e.newTx(tok, map[string]any{"category_id": food.ID, "amount": 100, "date": "2026-11-01"})
	e.newTx(tok, map[string]any{"category_id": food.ID, "amount": 50, "date": "2026-11-30"})
	e.newTx(tok, map[string]any{"category_id": fun.ID, "amount": 500, "date": "2026-11-15"})
	e.newTx(tok, map[string]any{"category_id": pay.ID, "amount": 1000, "date": "2026-11-25"})
	e.newTx(tok, map[string]any{"category_id": food.ID, "amount": 999, "date": "2026-12-01"}) // other month
	e.newTx(bt, map[string]any{"category_id": e.newCategory(bt, "Makan", "expense").ID, "amount": 777, "date": "2026-11-02"})

	s := e.summary(tok, "2026-11")
	if s.Month != "2026-11" || s.TotalIncome != 1000 || s.TotalExpense != 650 || s.Net != 350 {
		t.Fatalf("totals %+v", s)
	}
	if len(s.Income) != 1 || s.Income[0] != (summaryLine{Category: pay, Total: 1000}) {
		t.Fatalf("income %+v", s.Income)
	}
	if len(s.Expense) != 2 || s.Expense[0] != (summaryLine{Category: fun, Total: 500}) ||
		s.Expense[1] != (summaryLine{Category: food, Total: 150}) {
		t.Fatalf("expense %+v", s.Expense)
	}

	if b := e.summary(bt, "2026-11"); b.TotalExpense != 777 || b.TotalIncome != 0 || len(b.Expense) != 1 || len(b.Income) != 0 {
		t.Fatalf("bob %+v", b)
	}

	// Empty month: zeros and empty arrays, never null.
	r := e.do("GET", summaryPath+"?month=2027-01", tok, nil)
	want(t, r, 200, "ok")
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(r.Data, &raw)
	if string(raw["wallets"]) != "[]" {
		t.Fatalf("empty month wallets = %s", raw["wallets"])
	}
	if string(raw["income"]) != "[]" || string(raw["expense"]) != "[]" || string(raw["net"]) != "0" {
		t.Fatalf("empty month %s", r.Data)
	}

	// Daily totals: sparse, newest first, own Transactions only, sums match month.
	wantDaily := []dailyTotal{
		{"2026-11-30", 0, 50, -50},
		{"2026-11-25", 1000, 0, 1000},
		{"2026-11-15", 0, 500, -500},
		{"2026-11-01", 0, 100, -100},
	}
	if len(s.Daily) != len(wantDaily) {
		t.Fatalf("daily %+v", s.Daily)
	}
	var inc, exp int64
	for i, d := range s.Daily {
		if d != wantDaily[i] {
			t.Fatalf("daily[%d] = %+v, want %+v", i, d, wantDaily[i])
		}
		inc, exp = inc+d.TotalIncome, exp+d.TotalExpense
	}
	if inc != s.TotalIncome || exp != s.TotalExpense {
		t.Fatalf("daily sums %d/%d vs %+v", inc, exp, s)
	}
	if string(raw["daily"]) != "[]" {
		t.Fatalf("empty month daily = %s", raw["daily"])
	}

	// Moving a Transaction to a Category of the other Direction moves its total.
	tx := e.newTx(tok, map[string]any{"category_id": food.ID, "amount": 300, "date": "2026-11-10"})
	want(t, e.do("PATCH", txPath+"/"+tx.ID, tok, map[string]any{"category_id": pay.ID}), 200, "ok")
	if s = e.summary(tok, "2026-11"); s.TotalIncome != 1300 || s.TotalExpense != 650 || s.Net != 650 {
		t.Fatalf("after move %+v", s)
	}
	if d := s.Daily[3]; d.Date != "2026-11-10" || d.TotalIncome != 300 || d.TotalExpense != 0 {
		t.Fatalf("daily after move %+v", s.Daily)
	}

	// Per-Wallet breakdown: ordered by lower(name), only Wallets with a
	// Transaction that month, sums match the month.
	bank := e.newWallet(tok, map[string]any{"name": "bank"})
	idle := e.newWallet(tok, map[string]any{"name": "Idle"})
	e.newTx(tok, map[string]any{"wallet_id": bank.ID, "category_id": food.ID, "amount": 25, "date": "2026-11-05"})
	e.newTx(tok, map[string]any{"wallet_id": bank.ID, "category_id": pay.ID, "amount": 40, "date": "2026-11-06"})
	e.newTx(tok, map[string]any{"wallet_id": idle.ID, "category_id": food.ID, "amount": 9, "date": "2026-12-02"}) // other month
	s = e.summary(tok, "2026-11")
	if len(s.Wallets) != 2 || s.Wallets[0].Wallet.ID != bank.ID || s.Wallets[0].Wallet.Name != "bank" ||
		s.Wallets[0].TotalIncome != 40 || s.Wallets[0].TotalExpense != 25 || s.Wallets[0].Net != 15 ||
		s.Wallets[1].Wallet.Name != "Dompet" || s.Wallets[1].TotalIncome != 1300 ||
		s.Wallets[1].TotalExpense != 650 || s.Wallets[1].Net != 650 {
		t.Fatalf("wallets %+v", s.Wallets)
	}
	inc, exp = 0, 0
	for _, w := range s.Wallets {
		inc, exp = inc+w.TotalIncome, exp+w.TotalExpense
	}
	if inc != s.TotalIncome || exp != s.TotalExpense {
		t.Fatalf("wallet sums %d/%d vs %+v", inc, exp, s)
	}
}
