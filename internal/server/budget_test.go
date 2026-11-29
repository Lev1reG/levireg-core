package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Lev1reG/levireg-core/internal/auth"
)

const catPath = "/api/v1/budget/categories"

type category struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Direction string `json:"direction"`
}

func (e *testEnv) newCategory(token, name, direction string) category {
	e.t.Helper()
	r := e.do("POST", catPath, token, map[string]string{"name": name, "direction": direction})
	want(e.t, r, 201, "ok")
	var c category
	if err := json.Unmarshal(r.Data, &c); err != nil {
		e.t.Fatal(err)
	}
	return c
}

func (e *testEnv) listCategories(token string) []category {
	e.t.Helper()
	r := e.do("GET", catPath, token, nil)
	want(e.t, r, 200, "ok")
	var cs []category
	if err := json.Unmarshal(r.Data, &cs); err != nil {
		e.t.Fatal(err)
	}
	return cs
}

func TestCategoriesRequireSession(t *testing.T) {
	e := newEnv(t)
	for _, m := range []string{"GET", "POST"} {
		want(t, e.do(m, catPath, "", nil), 401, "unauthorized")
	}
	for _, m := range []string{"PATCH", "DELETE"} {
		want(t, e.do(m, catPath+"/x", "", nil), 401, "unauthorized")
	}
}

func TestCategoryCRUD(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	e.seed("root", auth.RoleSuperadmin, true)
	for _, u := range []string{"alice", "root"} { // both roles have access
		tok := e.token(u)
		if got := e.listCategories(tok); len(got) != 0 {
			t.Fatalf("want empty list, got %v", got)
		}
		if r := e.do("GET", catPath, tok, nil); string(r.Data) != "[]" {
			t.Fatalf("data = %s, want []", r.Data)
		}
	}

	tok := e.token("alice")
	c := e.newCategory(tok, "  Makan ", "expense")
	if c.Name != "Makan" || c.Direction != "expense" || c.ID == "" {
		t.Fatalf("bad category %+v", c)
	}
	e.newCategory(tok, "Makan", "income") // same name, other Direction

	r := e.do("PATCH", catPath+"/"+c.ID, tok, map[string]string{"name": "Jajan"})
	want(t, r, 200, "ok")
	var got category
	_ = json.Unmarshal(r.Data, &got)
	if got.Name != "Jajan" || got.Direction != "expense" {
		t.Fatalf("partial update changed wrong fields: %+v", got)
	}
	// Moving "Makan" to income would collide with the income "Makan".
	e.newCategory(tok, "Jajan", "income")
	r = e.do("PATCH", catPath+"/"+c.ID, tok, map[string]string{"direction": "income"})
	want(t, r, 409, "category_name_taken")
}

func TestCategoryPatchDirection(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	tok := e.token("alice")
	c := e.newCategory(tok, "Lainnya", "expense")
	r := e.do("PATCH", catPath+"/"+c.ID, tok, map[string]string{"direction": "income"})
	want(t, r, 200, "ok")
	var got category
	_ = json.Unmarshal(r.Data, &got)
	if got.Direction != "income" || got.Name != "Lainnya" {
		t.Fatalf("got %+v", got)
	}
	want(t, e.do("DELETE", catPath+"/"+c.ID, tok, nil), 200, "ok")
	if n := len(e.listCategories(tok)); n != 0 {
		t.Fatalf("%d categories left after delete", n)
	}
}

func TestCategoryValidation(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	tok := e.token("alice")
	c := e.newCategory(tok, "Gaji", "income")

	bad := []map[string]string{
		{"name": "", "direction": "income"},
		{"name": "   ", "direction": "income"},
		{"name": strings.Repeat("x", 51), "direction": "income"},
		{"name": "ok", "direction": "other"},
		{"name": "ok"},
	}
	for _, b := range bad {
		r := e.do("POST", catPath, tok, b)
		want(t, r, 422, "validation_failed")
		if len(r.Errors) == 0 {
			t.Fatalf("no field errors for %v", b)
		}
	}
	r := e.do("PATCH", catPath+"/"+c.ID, tok, map[string]string{"name": " ", "direction": "x"})
	want(t, r, 422, "validation_failed")
	if r.Errors["name"] == "" || r.Errors["direction"] == "" {
		t.Fatalf("errors = %v", r.Errors)
	}
	// 50 characters is the limit; multibyte counts as characters.
	e.newCategory(tok, strings.Repeat("é", 50), "income")
	want(t, e.do("POST", catPath, tok, "not an object"), 400, "bad_request")
}

func TestCategoryNameTaken(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	e.seed("bob", auth.RoleMember, true)
	tok := e.token("alice")
	e.newCategory(tok, "Makan", "expense")
	other := e.newCategory(tok, "Minum", "expense")

	want(t, e.do("POST", catPath, tok, map[string]string{"name": "mAKAN", "direction": "expense"}), 409, "category_name_taken")
	want(t, e.do("PATCH", catPath+"/"+other.ID, tok, map[string]string{"name": "makan"}), 409, "category_name_taken")
	e.newCategory(tok, "Makan", "income")
	e.newCategory(e.token("bob"), "Makan", "expense") // another User may reuse it
}

func TestCategoryIsolation(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	e.seed("root", auth.RoleSuperadmin, true)
	at, rt := e.token("alice"), e.token("root")
	c := e.newCategory(at, "Makan", "expense")

	if n := len(e.listCategories(rt)); n != 0 {
		t.Fatalf("superadmin sees %d of alice's categories", n)
	}
	path := catPath + "/" + c.ID
	want(t, e.do("PATCH", path, rt, map[string]string{"name": "Hacked"}), 404, "category_not_found")
	want(t, e.do("DELETE", path, rt, nil), 404, "category_not_found")
	want(t, e.do("PATCH", catPath+"/00000000-0000-4000-8000-000000000000", at, map[string]string{"name": "x"}), 404, "category_not_found")
	want(t, e.do("DELETE", catPath+"/not-a-uuid", at, nil), 404, "category_not_found")
	want(t, e.do("PATCH", catPath+"/not-a-uuid", at, map[string]string{"name": "x"}), 404, "category_not_found")

	if got := e.listCategories(at); len(got) != 1 || got[0].Name != "Makan" {
		t.Fatalf("alice's category changed: %+v", got)
	}
}

func TestDeleteUserRemovesCategories(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	e.newCategory(e.token("alice"), "Makan", "expense")
	if _, err := e.pool.Exec(t.Context(), "DELETE FROM auth.users WHERE username = 'alice'"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.pool.QueryRow(t.Context(), "SELECT count(*) FROM budget.categories").Scan(&n); err != nil || n != 0 {
		t.Fatalf("count = %d, err = %v", n, err)
	}
}
