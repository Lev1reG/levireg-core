package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Lev1reG/levireg-core/internal/auth"
)

const blogsPath = contentPath + "/blogs"

type blogResp struct {
	ID             string   `json:"id"`
	Slug           string   `json:"slug"`
	Title          string   `json:"title"`
	TLDR           string   `json:"tldr"`
	Body           *string  `json:"body"`
	Tags           []string `json:"tags"`
	CoverImageURL  *string  `json:"cover_image_url"`
	ReadingMinutes *int     `json:"reading_minutes"`
	PublishedOn    *string  `json:"published_on"`
	Status         string   `json:"status"`
	SlugLocked     bool     `json:"slug_locked"`
}

func decodeInto[T any](t *testing.T, r resp) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(r.Data, &v); err != nil {
		t.Fatalf("decode %q: %v", r.Raw, err)
	}
	return v
}

func superadmin(e *testEnv) string {
	e.seed("root", auth.RoleSuperadmin, true)
	return e.token("root")
}

// createBlog creates a Blog and removes it when the test ends.
func createBlog(t *testing.T, e *testEnv, root string, body map[string]any) blogResp {
	t.Helper()
	r := e.do("POST", blogsPath, root, body)
	want(t, r, 201, "ok")
	b := decodeInto[blogResp](t, r)
	t.Cleanup(func() { e.do("DELETE", blogsPath+"/"+b.ID, root, nil) })
	return b
}

func ready() map[string]any {
	return map[string]any{"status": "ready", "tldr": "short", "body": "# md\n", "reading_minutes": 3}
}

func patchBlog(t *testing.T, e *testEnv, root, id string, body map[string]any) blogResp {
	t.Helper()
	r := e.do("PATCH", blogsPath+"/"+id, root, body)
	want(t, r, 200, "ok")
	return decodeInto[blogResp](t, r)
}

func wantField(t *testing.T, r resp, field string) {
	t.Helper()
	if r.Status != 422 || r.Code != "validation_failed" || r.Errors[field] == "" {
		t.Fatalf("got %d %q %v, want Field error on %s", r.Status, r.Code, r.Errors, field)
	}
}

// publicIDs returns the ids of the public list in order, limited to among.
func publicIDs(t *testing.T, e *testEnv, among ...string) []string {
	t.Helper()
	r := e.do("GET", blogsPath, "", nil)
	want(t, r, 200, "ok")
	out := []string{}
	for _, b := range decodeInto[[]blogResp](t, r) {
		if b.Status != "ready" || b.Body == nil {
			t.Fatalf("public list leaked %+v", b)
		}
		if slices.Contains(among, b.ID) {
			out = append(out, b.ID)
		}
	}
	return out
}

func TestBlogCRUD(t *testing.T) {
	e := newEnv(t)
	e.seed("alice", auth.RoleMember, true)
	root, member := superadmin(e), e.token("alice")

	b := createBlog(t, e, root, map[string]any{"title": " Hello, World! "})
	if b.Slug != "hello-world" || b.Status != "draft" || b.Title != "Hello, World!" || b.SlugLocked ||
		b.PublishedOn != nil || b.ReadingMinutes != nil || b.CoverImageURL != nil || b.Tags == nil || b.Body == nil {
		t.Fatalf("new blog = %+v", b)
	}
	one := blogsPath + "/" + b.ID

	for _, c := range []struct{ method, path string }{
		{"POST", blogsPath}, {"GET", blogsPath + "/manage"}, {"GET", one}, {"PATCH", one}, {"DELETE", one},
	} {
		want(t, e.do(c.method, c.path, "", map[string]any{"title": "x"}), 401, "unauthorized")
		want(t, e.do(c.method, c.path, member, map[string]any{"title": "x"}), 403, "forbidden")
	}

	got := patchBlog(t, e, root, b.ID, map[string]any{"body": "  indented\n", "tags": []string{" go "}, "cover_image_url": "https://x.io/a.png"})
	if *got.Body != "  indented\n" || !slices.Equal(got.Tags, []string{"go"}) || got.Title != "Hello, World!" || got.CoverImageURL == nil {
		t.Fatalf("patched = %+v", got)
	}
	got = patchBlog(t, e, root, b.ID, map[string]any{"cover_image_url": "", "tags": []string{}})
	if got.CoverImageURL != nil || len(got.Tags) != 0 || *got.Body != "  indented\n" {
		t.Fatalf("cleared = %+v", got)
	}
	want(t, e.do("GET", one, root, nil), 200, "ok")

	r := e.do("GET", blogsPath+"/manage?per_page=1", root, nil)
	want(t, r, 200, "ok")
	items := decodeInto[[]map[string]any](t, r)
	if len(items) != 1 || items[0]["id"] != b.ID || !strings.Contains(string(r.Raw), `"meta":{"page":1,"per_page":1,`) {
		t.Fatalf("manage = %s", r.Raw)
	}
	if _, has := items[0]["body"]; has {
		t.Fatal("managed list carries bodies")
	}
	want(t, e.do("GET", blogsPath+"/manage?page=0", root, nil), 422, "validation_failed")

	for field, body := range map[string]map[string]any{
		"title":           {"title": " "},
		"slug":            {"slug": "Bad--Slug"},
		"cover_image_url": {"cover_image_url": "/a.png"},
		"reading_minutes": {"reading_minutes": 0},
		"published_on":    {"published_on": "tomorrow"},
		"status":          {"status": "live"},
		"tags":            {"tags": []string{" "}},
		"tldr":            {"tldr": nil},
		"body":            {},
	} {
		wantField(t, e.do("PATCH", one, root, body), field)
	}
	wantField(t, e.do("POST", blogsPath, root, map[string]any{}), "title")
	wantField(t, e.do("POST", blogsPath, root, map[string]any{"title": "!!!"}), "slug")
	want(t, e.do("POST", blogsPath, root, map[string]any{"title": "x", "status": "ready"}), 400, "bad_request")
	want(t, e.do("POST", blogsPath, root, map[string]any{"title": "x", "Status": "ready"}), 400, "bad_request")
	want(t, e.do("PATCH", one, root, map[string]any{"titel": "x"}), 400, "bad_request")

	// Above the 64 KiB of other endpoints, below 1 MiB.
	patchBlog(t, e, root, b.ID, map[string]any{"body": strings.Repeat("a", 900<<10)})
	want(t, e.do("PATCH", one, root, map[string]any{"body": strings.Repeat("a", 1<<20)}), 400, "bad_request")
	want(t, e.do("PUT", contentPath+"/hero", root, map[string]any{"description": strings.Repeat("a", 65<<10)}), 400, "bad_request")

	want(t, e.do("DELETE", one, root, nil), 200, "ok")
	for _, m := range []string{"GET", "DELETE"} {
		want(t, e.do(m, one, root, nil), 404, "content_not_found")
	}
	want(t, e.do("PATCH", one, root, map[string]any{"title": "x"}), 404, "content_not_found")
	want(t, e.do("GET", blogsPath+"/nope", root, nil), 404, "content_not_found")
}

func TestBlogReadyRules(t *testing.T) {
	e := newEnv(t)
	root := superadmin(e)
	b := createBlog(t, e, root, map[string]any{"title": "Ready rules"})
	one := blogsPath + "/" + b.ID

	for _, field := range []string{"tldr", "body", "reading_minutes"} {
		body := ready()
		delete(body, field)
		wantField(t, e.do("PATCH", one, root, body), field)
	}
	body := ready()
	body["cover_image_url"] = "https://x.io/a.png"
	wantField(t, e.do("PATCH", one, root, body), "cover_image_alt")
	if ids := publicIDs(t, e, b.ID); len(ids) != 0 {
		t.Fatal("Draft is public")
	}

	got := patchBlog(t, e, root, b.ID, ready())
	today := time.Now().In(time.FixedZone("Asia/Jakarta", 7*3600)).Format(time.DateOnly)
	if got.Status != "ready" || !got.SlugLocked || got.PublishedOn == nil || *got.PublishedOn != today {
		t.Fatalf("ready = %+v", got)
	}
	for field, body := range map[string]map[string]any{
		"tldr":            {"tldr": " "},
		"body":            {"body": " \n"},
		"cover_image_alt": {"cover_image_url": "https://x.io/a.png"},
		"slug":            {"slug": "other"},
	} {
		wantField(t, e.do("PATCH", one, root, body), field)
	}

	patchBlog(t, e, root, b.ID, map[string]any{"published_on": "2020-02-03", "title": "Renamed", "slug": b.Slug})
	got = patchBlog(t, e, root, b.ID, map[string]any{"status": "draft"})
	if !got.SlugLocked || got.Slug != b.Slug {
		t.Fatalf("back to Draft = %+v", got)
	}
	if ids := publicIDs(t, e, b.ID); len(ids) != 0 {
		t.Fatal("Draft is public")
	}
	wantField(t, e.do("PATCH", one, root, map[string]any{"slug": "other"}), "slug")
	got = patchBlog(t, e, root, b.ID, map[string]any{"status": "ready"})
	if *got.PublishedOn != "2020-02-03" {
		t.Fatalf("published_on = %s", *got.PublishedOn)
	}
}

func TestBlogSlugAndOrder(t *testing.T) {
	e := newEnv(t)
	root := superadmin(e)
	a := createBlog(t, e, root, map[string]any{"title": "Order A"})
	b := createBlog(t, e, root, map[string]any{"title": "x", "slug": "order-b"})
	c := createBlog(t, e, root, map[string]any{"title": "Order C"})

	want(t, e.do("POST", blogsPath, root, map[string]any{"title": "order a"}), 409, "slug_taken")
	want(t, e.do("PATCH", blogsPath+"/"+b.ID, root, map[string]any{"slug": a.Slug}), 409, "slug_taken")
	if got := patchBlog(t, e, root, b.ID, map[string]any{"slug": "order-b2"}); got.Slug != "order-b2" {
		t.Fatalf("slug = %s", got.Slug)
	}

	// b ties with a on published_on but became Ready later.
	for _, x := range []struct{ id, date string }{{a.ID, "2021-01-01"}, {b.ID, "2021-01-01"}, {c.ID, "2020-01-01"}} {
		body := ready()
		body["published_on"] = x.date
		patchBlog(t, e, root, x.id, body)
	}
	if got := publicIDs(t, e, a.ID, b.ID, c.ID); !slices.Equal(got, []string{b.ID, a.ID, c.ID}) {
		t.Fatalf("order = %v", got)
	}
	r := e.do("GET", blogsPath, "", nil)
	for _, hidden := range []string{"slug_locked", "created_at", "updated_at", `"meta"`} {
		if strings.Contains(string(r.Raw), hidden) {
			t.Fatalf("public list carries %s", hidden)
		}
	}
	if strings.Contains(string(e.do("GET", contentPath, "", nil).Raw), "blogs") {
		t.Fatal("GET /content changed")
	}
}

func TestBlogUnpublishedChanges(t *testing.T) {
	hook := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer hook.Close()
	e := newEnvHook(t, hook.URL)
	root := superadmin(e)
	const publish = contentPath + "/publish"

	// step publishes, runs do, and checks whether it raised Unpublished changes.
	step := func(name string, raised bool, do func()) {
		t.Helper()
		want(t, e.do("POST", publish, root, nil), 200, "ok")
		do()
		got := decodeInto[struct {
			Unpublished bool `json:"unpublished_changes"`
		}](t, e.do("GET", publish, root, nil))
		if got.Unpublished != raised {
			t.Fatalf("%s: unpublished = %v", name, got.Unpublished)
		}
	}
	var id string
	patch := func(body map[string]any) func() {
		return func() { patchBlog(t, e, root, id, body) }
	}
	remove := func() { want(t, e.do("DELETE", blogsPath+"/"+id, root, nil), 200, "ok") }

	step("create Draft", false, func() { id = createBlog(t, e, root, map[string]any{"title": "Unpub"}).ID })
	step("edit Draft", false, patch(map[string]any{"tldr": "t"}))
	step("delete Draft", false, remove)
	id = createBlog(t, e, root, map[string]any{"title": "Unpub"}).ID
	step("become Ready", true, patch(ready()))
	step("edit Ready", true, patch(map[string]any{"tldr": "new"}))
	step("back to Draft", true, patch(map[string]any{"status": "draft"}))
	patch(map[string]any{"status": "ready"})()
	step("delete Ready", true, remove)
}
