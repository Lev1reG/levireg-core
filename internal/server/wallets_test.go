package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Lev1reG/levireg-core/internal/auth"
)

const walletPath = "/api/v1/budget/wallets"

type wallet struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	OpeningBalance int64  `json:"opening_balance"`
	Balance        int64  `json:"balance"`
}

func (e *testEnv) newWallet(token string, body map[string]any) wallet {
	e.t.Helper()
	r := e.do("POST", walletPath, token, body)
	want(e.t, r, 201, "ok")
	var w wallet
	if err := json.Unmarshal(r.Data, &w); err != nil {
		e.t.Fatal(err)
	}
	return w
}

func (e *testEnv) listWallets(token string) []wallet {
	e.t.Helper()
	r := e.do("GET", walletPath, token, nil)
	want(e.t, r, 200, "ok")
	var ws []wallet
	if err := json.Unmarshal(r.Data, &ws); err != nil {
		e.t.Fatal(err)
	}
	return ws
}

func TestWalletsRequireSession(t *testing.T) {
	e := newEnv(t)
	for _, m := range []string{"GET", "POST"} {
		want(t, e.do(m, walletPath, "", nil), 401, "unauthorized")
	}
	for _, m := range []string{"PATCH", "DELETE"} {
		want(t, e.do(m, walletPath+"/x", "", nil), 401, "unauthorized")
	}
}

func TestWalletCRUD(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	e.seed("root", auth.RoleSuperadmin, true)
	for _, u := range []string{"alice", "root"} {
		if r := e.do("GET", walletPath, e.token(u), nil); string(r.Data) != "[]" {
			t.Fatalf("data = %s, want []", r.Data)
		}
	}

	tok := e.token("alice")
	w := e.newWallet(tok, map[string]any{"name": "  Tunai "})
	if w.Name != "Tunai" || w.OpeningBalance != 0 || w.Balance != 0 || w.ID == "" {
		t.Fatalf("bad wallet %+v", w)
	}
	neg := e.newWallet(tok, map[string]any{"name": "bca", "opening_balance": -50000})
	if neg.OpeningBalance != -50000 || neg.Balance != -50000 {
		t.Fatalf("bad wallet %+v", neg)
	}
	e.newWallet(tok, map[string]any{"name": "Dana", "opening_balance": 1})
	if got := e.listWallets(tok); len(got) != 3 || got[0].Name != "bca" || got[1].Name != "Dana" || got[2].Name != "Tunai" {
		t.Fatalf("order = %+v", got)
	}

	r := e.do("PATCH", walletPath+"/"+w.ID, tok, map[string]any{"opening_balance": 999999999999})
	want(t, r, 200, "ok")
	var got wallet
	_ = json.Unmarshal(r.Data, &got)
	if got.Name != "Tunai" || got.OpeningBalance != 999999999999 || got.Balance != got.OpeningBalance {
		t.Fatalf("partial update changed wrong fields: %+v", got)
	}
	r = e.do("PATCH", walletPath+"/"+w.ID, tok, map[string]any{"name": "Cash"})
	want(t, r, 200, "ok")
	_ = json.Unmarshal(r.Data, &got)
	if got.Name != "Cash" || got.OpeningBalance != 999999999999 {
		t.Fatalf("partial update changed wrong fields: %+v", got)
	}

	want(t, e.do("DELETE", walletPath+"/"+w.ID, tok, nil), 200, "ok")
	if n := len(e.listWallets(tok)); n != 2 {
		t.Fatalf("%d wallets left, want 2", n)
	}
}

func TestWalletValidation(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	tok := e.token("alice")
	w := e.newWallet(tok, map[string]any{"name": "Tunai"})

	bad := []map[string]any{
		{},
		{"name": ""},
		{"name": "   "},
		{"name": strings.Repeat("x", 51)},
		{"name": "ok", "opening_balance": 1.5},
		{"name": "ok", "opening_balance": 1000000000000},
		{"name": "ok", "opening_balance": -1000000000000},
	}
	for _, b := range bad {
		r := e.do("POST", walletPath, tok, b)
		want(t, r, 422, "validation_failed")
		if len(r.Errors) == 0 {
			t.Fatalf("no field errors for %v", b)
		}
	}
	r := e.do("PATCH", walletPath+"/"+w.ID, tok, map[string]any{"name": " ", "opening_balance": 0.5})
	want(t, r, 422, "validation_failed")
	if r.Errors["name"] == "" || r.Errors["opening_balance"] == "" {
		t.Fatalf("errors = %v", r.Errors)
	}
	e.newWallet(tok, map[string]any{"name": strings.Repeat("é", 50), "opening_balance": -999999999999})
	want(t, e.do("POST", walletPath, tok, "not an object"), 400, "bad_request")
}

func TestWalletNameTaken(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	e.seed("bob", auth.RoleMember, true)
	tok := e.token("alice")
	e.newWallet(tok, map[string]any{"name": "Tunai"})
	other := e.newWallet(tok, map[string]any{"name": "BCA"})

	want(t, e.do("POST", walletPath, tok, map[string]any{"name": "tUNAI"}), 409, "wallet_name_taken")
	want(t, e.do("PATCH", walletPath+"/"+other.ID, tok, map[string]any{"name": "tunai"}), 409, "wallet_name_taken")
	e.newWallet(e.token("bob"), map[string]any{"name": "Tunai"}) // another User may reuse it
}

func TestWalletIsolation(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	e.seed("root", auth.RoleSuperadmin, true)
	at, rt := e.token("alice"), e.token("root")
	w := e.newWallet(at, map[string]any{"name": "Tunai"})

	if n := len(e.listWallets(rt)); n != 0 {
		t.Fatalf("superadmin sees %d of alice's wallets", n)
	}
	path := walletPath + "/" + w.ID
	want(t, e.do("PATCH", path, rt, map[string]any{"name": "Hacked"}), 404, "wallet_not_found")
	want(t, e.do("DELETE", path, rt, nil), 404, "wallet_not_found")
	want(t, e.do("PATCH", walletPath+"/00000000-0000-4000-8000-000000000000", at, map[string]any{"name": "x"}), 404, "wallet_not_found")
	want(t, e.do("DELETE", walletPath+"/not-a-uuid", at, nil), 404, "wallet_not_found")
	want(t, e.do("PATCH", walletPath+"/not-a-uuid", at, map[string]any{"name": "x"}), 404, "wallet_not_found")

	if got := e.listWallets(at); len(got) != 1 || got[0].Name != "Tunai" {
		t.Fatalf("alice's wallet changed: %+v", got)
	}
}

func TestDeleteUserRemovesWallets(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	e.newWallet(e.token("alice"), map[string]any{"name": "Tunai"})
	if _, err := e.pool.Exec(t.Context(), "DELETE FROM auth.users WHERE username = 'alice'"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.pool.QueryRow(t.Context(), "SELECT count(*) FROM budget.wallets").Scan(&n); err != nil || n != 0 {
		t.Fatalf("count = %d, err = %v", n, err)
	}
}
