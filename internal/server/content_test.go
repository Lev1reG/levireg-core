package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Lev1reG/levireg-core/internal/auth"
)

const contentPath = "/api/v1/content"

type contentResp struct {
	Hero struct {
		Phrases     []string `json:"phrases"`
		Description string   `json:"description"`
	} `json:"hero"`
	WorkExperiences []struct {
		ID             string  `json:"id"`
		Company        string  `json:"company"`
		Position       string  `json:"position"`
		Link           *string `json:"link"`
		EmploymentType string  `json:"employment_type"`
	} `json:"work_experiences"`
	Education []struct{ University string } `json:"education"`
	Projects  []struct {
		Title        string   `json:"title"`
		Link         *string  `json:"link"`
		Technologies []string `json:"technologies"`
	} `json:"projects"`
	Journey []struct{ Title string } `json:"journey"`
}

func TestContentAggregateIsPublicAndSeeded(t *testing.T) {
	e := newEnv(t)
	r := e.do("GET", contentPath, "", nil)
	want(t, r, 200, "ok")
	var c contentResp
	if err := json.Unmarshal(r.Data, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Hero.Phrases) != 5 || c.Hero.Phrases[0] != "Software Engineer" || c.Hero.Description == "" {
		t.Fatalf("hero = %+v", c.Hero)
	}
	if len(c.WorkExperiences) != 6 || c.WorkExperiences[0].Company != "ArachnoVa" || c.WorkExperiences[5].EmploymentType != "Part-Time" || c.WorkExperiences[0].ID == "" {
		t.Fatalf("work = %+v", c.WorkExperiences)
	}
	if len(c.Education) != 1 || c.Education[0].University != "Universitas Gadjah Mada" {
		t.Fatalf("education = %+v", c.Education)
	}
	if len(c.Projects) != 9 || c.Projects[0].Title != "Legal Kreatif" || c.Projects[8].Title != "LaLoChain" ||
		c.Projects[2].Link != nil || len(c.Projects[0].Technologies) != 5 {
		t.Fatalf("projects = %+v", c.Projects)
	}
	if len(c.Journey) != 1 || c.Journey[0].Title != "Launched Personal Website" {
		t.Fatalf("journey = %+v", c.Journey)
	}
}

func TestContentCollections(t *testing.T) {
	e := newEnv(t)
	for path, n := range map[string]int{"work-experiences": 6, "education": 1, "projects": 9, "journey": 1} {
		r := e.do("GET", contentPath+"/"+path, "", nil)
		want(t, r, 200, "ok")
		var items []map[string]any
		if err := json.Unmarshal(r.Data, &items); err != nil || len(items) != n {
			t.Fatalf("%s: %d items (%v), want %d", path, len(items), err, n)
		}
		if strings.Contains(string(r.Raw), `"meta"`) {
			t.Fatalf("%s must not be paginated", path)
		}
	}
}

func TestReplaceHero(t *testing.T) {
	e := newEnv(t)
	var phrases []string
	var desc string
	if err := e.pool.QueryRow(context.Background(), "SELECT phrases, description FROM content.hero").Scan(&phrases, &desc); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // other tests expect the seeded Hero
		_, _ = e.pool.Exec(context.Background(), "UPDATE content.hero SET phrases = $1, description = $2", phrases, desc)
	})
	e.seed("alice", auth.RoleMember, true)
	e.seed("root", auth.RoleSuperadmin, true)
	path := contentPath + "/hero"
	member, root := e.token("alice"), e.token("root")
	body := map[string]any{"phrases": []string{" One ", "Two"}, "description": "  New text "}

	want(t, e.do("PUT", path, "", body), 401, "unauthorized")
	want(t, e.do("PUT", path, member, body), 403, "forbidden")

	for name, b := range map[string]map[string]any{
		"empty description": {"phrases": []string{"a"}, "description": " "},
		"no phrases":        {"phrases": []string{}, "description": "d"},
		"blank phrase":      {"phrases": []string{"a", " "}, "description": "d"},
		"null phrases":      {"description": "d"},
	} {
		r := e.do("PUT", path, root, b)
		if r.Status != 422 || r.Code != "validation_failed" || len(r.Errors) == 0 {
			t.Fatalf("%s: got %d %q %v", name, r.Status, r.Code, r.Errors)
		}
	}

	r := e.do("PUT", path, root, body)
	want(t, r, 200, "ok")
	r = e.do("GET", contentPath, "", nil)
	var c contentResp
	_ = json.Unmarshal(r.Data, &c)
	if len(c.Hero.Phrases) != 2 || c.Hero.Phrases[0] != "One" || c.Hero.Description != "New text" {
		t.Fatalf("hero = %+v", c.Hero)
	}
}

func listItems(t *testing.T, e *testEnv, coll string) []map[string]any {
	t.Helper()
	var out []map[string]any
	if err := json.Unmarshal(e.do("GET", contentPath+"/"+coll, "", nil).Data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestContentWrites(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	e.seed("root", auth.RoleSuperadmin, true)
	member, root := e.token("alice"), e.token("root")

	cases := []struct {
		coll    string
		valid   map[string]any
		patch   map[string]any
		field   string // text field changed by patch
		invalid map[string]map[string]any
	}{
		{"work-experiences",
			map[string]any{"company": " Acme ", "position": "Dev", "period": "2026", "description": "**md**", "employment_type": "Contract"},
			map[string]any{"position": "Lead"}, "position",
			map[string]map[string]any{
				"empty company":  {"company": " ", "position": "p", "period": "x", "description": "d", "employment_type": "Contract"},
				"bad type":       {"company": "c", "position": "p", "period": "x", "description": "d", "employment_type": "Boss"},
				"relative href":  {"company": "c", "position": "p", "period": "x", "description": "d", "employment_type": "Contract", "link": "/x"},
				"missing fields": {},
			}},
		{"education",
			map[string]any{"university": "U", "degree": "D", "period": "2020", "link": "https://u.edu"},
			map[string]any{"degree": "MSc"}, "degree",
			map[string]map[string]any{"ftp link": {"university": "U", "degree": "D", "period": "p", "link": "ftp://x.io"}}},
		{"projects",
			map[string]any{"title": "P", "description": "d", "technologies": []string{" Go ", "SQL"}},
			map[string]any{"title": "Q"}, "title",
			map[string]map[string]any{
				"no tech":    {"title": "P", "description": "d", "technologies": []string{}},
				"blank tech": {"title": "P", "description": "d", "technologies": []string{" "}},
				"null tech":  {"title": "P", "description": "d"},
			}},
		{"journey",
			map[string]any{"title": "T", "description": "d", "period": "now"},
			map[string]any{"period": "later"}, "period",
			map[string]map[string]any{"blank": {"title": "T", "description": " ", "period": "p"}}},
	}
	for _, c := range cases {
		t.Run(c.coll, func(t *testing.T) {
			path := contentPath + "/" + c.coll
			want(t, e.do("POST", path, "", c.valid), 401, "unauthorized")
			want(t, e.do("POST", path, member, c.valid), 403, "forbidden")
			want(t, e.do("PATCH", path+"/x", member, c.patch), 403, "forbidden")
			want(t, e.do("DELETE", path+"/x", "", nil), 401, "unauthorized")
			before := len(listItems(t, e, c.coll))

			for name, b := range c.invalid {
				r := e.do("POST", path, root, b)
				if r.Status != 422 || r.Code != "validation_failed" || len(r.Errors) == 0 {
					t.Fatalf("%s: got %d %q %v", name, r.Status, r.Code, r.Errors)
				}
			}
			if n := len(listItems(t, e, c.coll)); n != before {
				t.Fatalf("invalid create changed count %d -> %d", before, n)
			}

			r := e.do("POST", path, root, c.valid)
			want(t, r, 201, "ok")
			var created map[string]any
			_ = json.Unmarshal(r.Data, &created)
			id, _ := created["id"].(string)
			t.Cleanup(func() { e.do("DELETE", path+"/"+id, root, nil) })
			items := listItems(t, e, c.coll)
			if len(items) != before+1 || items[len(items)-1]["id"] != id {
				t.Fatalf("created item not appended last: %v", items)
			}

			r = e.do("PATCH", path+"/"+id, root, c.patch)
			want(t, r, 200, "ok")
			var patched map[string]any
			_ = json.Unmarshal(r.Data, &patched)
			for k, v := range created {
				wantV := v
				if pv, ok := c.patch[k]; ok {
					wantV = pv
				}
				if k == "technologies" || k == "link" {
					continue // compared via JSON below
				}
				if patched[k] != wantV {
					t.Fatalf("%s: patched %v, want %v", k, patched[k], wantV)
				}
			}
			if a, _ := json.Marshal(created["technologies"]); string(a) != "null" {
				if b, _ := json.Marshal(patched["technologies"]); string(a) != string(b) {
					t.Fatalf("technologies changed: %s -> %s", a, b)
				}
			}
			r = e.do("PATCH", path+"/"+id, root, map[string]any{c.field: " "})
			want(t, r, 422, "validation_failed")

			want(t, e.do("PATCH", path+"/00000000-0000-0000-0000-000000000000", root, c.patch), 404, "content_not_found")
			want(t, e.do("PATCH", path+"/not-a-uuid", root, c.patch), 404, "content_not_found")
			want(t, e.do("DELETE", path+"/"+id, root, nil), 200, "ok")
			want(t, e.do("DELETE", path+"/"+id, root, nil), 404, "content_not_found")
			if n := len(listItems(t, e, c.coll)); n != before {
				t.Fatalf("count %d, want %d", n, before)
			}
		})
	}
	want(t, e.do("POST", contentPath+"/nope", root, map[string]any{}), 404, "content_not_found")
}

func TestContentWriteEdgeCases(t *testing.T) {
	e := newEnv(t)
	e.seed("root", auth.RoleSuperadmin, true)
	root := e.token("root")
	path := contentPath + "/projects"
	create := func(b map[string]any) string {
		r := e.do("POST", path, root, b)
		want(t, r, 201, "ok")
		var p struct{ ID string }
		_ = json.Unmarshal(r.Data, &p)
		t.Cleanup(func() { e.do("DELETE", path+"/"+p.ID, root, nil) })
		return p.ID
	}
	base := func() map[string]any {
		return map[string]any{"title": "P", "description": "d", "technologies": []string{"Go"}, "link": "https://x.io"}
	}
	id := create(base())

	// "" clears the link; omitted keeps it.
	want(t, e.do("PATCH", path+"/"+id, root, map[string]any{"title": "Q"}), 200, "ok")
	r := e.do("PATCH", path+"/"+id, root, map[string]any{"link": ""})
	want(t, r, 200, "ok")
	var got struct {
		Title string
		Link  *string
	}
	_ = json.Unmarshal(r.Data, &got)
	if got.Link != nil || got.Title != "Q" {
		t.Fatalf("after clear: %+v", got)
	}
	// "" on create means no link.
	b := base()
	b["link"] = ""
	r = e.do("POST", path, root, b)
	want(t, r, 201, "ok")
	var p2 struct {
		ID   string
		Link *string
	}
	_ = json.Unmarshal(r.Data, &p2)
	t.Cleanup(func() { e.do("DELETE", path+"/"+p2.ID, root, nil) })
	if p2.Link != nil {
		t.Fatalf("create with empty link stored %q", *p2.Link)
	}

	// typo, null, empty patch, NUL.
	want(t, e.do("PATCH", path+"/"+id, root, map[string]any{"titel": "x"}), 400, "bad_request")
	for name, body := range map[string]map[string]any{
		"null technologies": {"technologies": nil},
		"empty patch":       {},
		"NUL title":         {"title": "a\x00b"},
		"NUL technology":    {"technologies": []string{"a\x00"}},
	} {
		r := e.do("PATCH", path+"/"+id, root, body)
		if r.Status != 422 || r.Code != "validation_failed" || len(r.Errors) == 0 {
			t.Fatalf("%s: got %d %q %v", name, r.Status, r.Code, r.Errors)
		}
	}

	// concurrent creates get distinct positions.
	const n = 8
	ids := make(chan string, n)
	for range n {
		go func() {
			r := e.do("POST", path, root, base())
			var p struct{ ID string }
			_ = json.Unmarshal(r.Data, &p)
			ids <- p.ID
		}()
	}
	for range n {
		pid := <-ids
		t.Cleanup(func() { e.do("DELETE", path+"/"+pid, root, nil) })
	}
	var dup int
	if err := e.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM (SELECT sort_position FROM content.projects GROUP BY 1 HAVING count(*) > 1) d").Scan(&dup); err != nil || dup != 0 {
		t.Fatalf("duplicate sort_position groups: %d (%v)", dup, err)
	}
}

func TestReorderContent(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	e.seed("root", auth.RoleSuperadmin, true)
	member, root := e.token("alice"), e.token("root")

	ids := func(coll string) []string {
		var out []string
		for _, it := range listItems(t, e, coll) {
			out = append(out, it["id"].(string))
		}
		return out
	}
	extra := map[string]map[string]any{
		"work-experiences": {"company": "C", "position": "P", "period": "x", "description": "d", "employment_type": "Contract"},
		"education":        {"university": "U", "degree": "D", "period": "x"},
		"projects":         {"title": "T", "description": "d", "technologies": []string{"Go"}},
		"journey":          {"title": "T", "description": "d", "period": "x"},
	}
	for coll, item := range extra {
		t.Run(coll, func(t *testing.T) {
			path := contentPath + "/" + coll + "/order"
			// top up to 2 items so a reorder is observable on thinly seeded collections
			for len(ids(coll)) < 2 {
				r := e.do("POST", contentPath+"/"+coll, root, item)
				want(t, r, 201, "ok")
				var created map[string]any
				_ = json.Unmarshal(r.Data, &created)
				t.Cleanup(func() { e.do("DELETE", contentPath+"/"+coll+"/"+created["id"].(string), root, nil) })
			}
			orig := ids(coll)
			rev := slices.Clone(orig)
			slices.Reverse(rev)
			body := func(ids []string) map[string]any { return map[string]any{"ids": ids} }

			want(t, e.do("PUT", path, "", body(rev)), 401, "unauthorized")
			want(t, e.do("PUT", path, member, body(rev)), 403, "forbidden")

			zero := "00000000-0000-0000-0000-000000000000"
			bad := map[string][]string{
				"missing":   orig[1:],
				"unknown":   append([]string{zero}, orig[1:]...),
				"duplicate": append([]string{orig[0]}, orig...),
				"malformed": append([]string{"nope"}, orig[1:]...),
				"empty":     {},
			}
			for name, b := range bad {
				r := e.do("PUT", path, root, body(b))
				if r.Status != 422 || r.Code != "validation_failed" || r.Errors["ids"] == "" {
					t.Fatalf("%s: got %d %q %v", name, r.Status, r.Code, r.Errors)
				}
			}
			want(t, e.do("PUT", path, root, map[string]any{}), 422, "validation_failed")
			if got := ids(coll); !slices.Equal(got, orig) {
				t.Fatalf("rejected reorder changed order")
			}

			t.Cleanup(func() { e.do("PUT", path, root, body(orig)) })
			want(t, e.do("PUT", path, root, body(rev)), 200, "ok")
			if got := ids(coll); !slices.Equal(got, rev) {
				t.Fatalf("list order %v, want %v", got, rev)
			}
		})
	}
	want(t, e.do("PUT", contentPath+"/nope/order", root, map[string]any{"ids": []string{}}), 404, "content_not_found")

	// aggregate read follows the new order too
	path := contentPath + "/projects/order"
	orig := ids("projects")
	t.Cleanup(func() { e.do("PUT", path, root, map[string]any{"ids": orig}) })
	rev := slices.Clone(orig)
	slices.Reverse(rev)
	want(t, e.do("PUT", path, root, map[string]any{"ids": rev}), 200, "ok")
	var agg contentResp
	if err := json.Unmarshal(e.do("GET", contentPath, "", nil).Data, &agg); err != nil {
		t.Fatal(err)
	}
	items := listItems(t, e, "projects")
	if len(agg.Projects) != len(items) {
		t.Fatalf("aggregate has %d projects, list %d", len(agg.Projects), len(items))
	}
	for i, it := range items {
		if agg.Projects[i].Title != it["title"] {
			t.Fatalf("aggregate order differs from list at %d", i)
		}
	}
	if got := ids("projects"); !slices.Equal(got, rev) {
		t.Fatalf("order %v, want %v", got, rev)
	}
}

func TestPublish(t *testing.T) {
	var hits atomic.Int32
	var status atomic.Int32
	status.Store(200)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			hits.Add(1)
		}
		w.WriteHeader(int(status.Load()))
	}))
	defer hook.Close()

	e := newEnvHook(t, hook.URL)
	e.seed("alice", auth.RoleMember, true)
	e.seed("root", auth.RoleSuperadmin, true)
	member, root := e.token("alice"), e.token("root")
	const path = contentPath + "/publish"

	want(t, e.do("POST", path, "", nil), 401, "unauthorized")
	want(t, e.do("POST", path, member, nil), 403, "forbidden")
	if hits.Load() != 0 {
		t.Fatal("hook called without Superadmin")
	}

	want(t, e.do("GET", path, "", nil), 401, "unauthorized")
	want(t, e.do("GET", path, member, nil), 403, "forbidden")
	unpublished := func() bool {
		t.Helper()
		r := e.do("GET", path, root, nil)
		want(t, r, 200, "ok")
		var s struct {
			Unpublished bool    `json:"unpublished_changes"`
			ChangedAt   *string `json:"changed_at"`
		}
		if err := json.Unmarshal(r.Data, &s); err != nil {
			t.Fatal(err)
		}
		if s.Unpublished && s.ChangedAt == nil && hits.Load() > 0 {
			t.Fatal("unpublished after a Publish but changed_at is null")
		}
		return s.Unpublished
	}
	var agg contentResp
	if err := json.Unmarshal(e.do("GET", contentPath, "", nil).Data, &agg); err != nil {
		t.Fatal(err)
	}
	touch := func() { // same Hero, still a write
		t.Helper()
		want(t, e.do("PUT", contentPath+"/hero", root, agg.Hero), 200, "ok")
	}

	touch()
	if !unpublished() {
		t.Fatal("write not reported as Unpublished changes")
	}
	want(t, e.do("POST", path, root, nil), 200, "ok")
	if hits.Load() != 1 {
		t.Fatalf("hook hits = %d, want 1", hits.Load())
	}
	if unpublished() {
		t.Fatal("Unpublished changes right after Publish")
	}

	touch()
	status.Store(500)
	want(t, e.do("POST", path, root, nil), 502, "publish_failed")
	if !unpublished() {
		t.Fatal("failed Publish cleared Unpublished changes")
	}

	hook.Close() // now unreachable
	want(t, e.do("POST", path, root, nil), 502, "publish_failed")

	e = newEnvHook(t, "")
	e.seed("root", auth.RoleSuperadmin, true)
	want(t, e.do("POST", path, e.token("root"), nil), 502, "publish_failed")
}
