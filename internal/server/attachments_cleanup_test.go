package server

import (
	"context"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/Lev1reG/levireg-core/internal/attachment"
	"github.com/Lev1reG/levireg-core/internal/db"
	"github.com/Lev1reG/levireg-core/internal/storage"
)

type cleanupEnv struct {
	*testEnv
	f    *fakeR2
	cfg  storage.R2
	root string
}

func newCleanupEnv(t *testing.T) cleanupEnv {
	t.Helper()
	e, f, cfg := newR2Env(t, 200)
	c := cleanupEnv{e, f, cfg, superadmin(e)}
	c.exec("DELETE FROM attachment.attachments")
	return c
}

func (c cleanupEnv) exec(sql string, args ...any) {
	c.t.Helper()
	if _, err := c.pool.Exec(context.Background(), sql, args...); err != nil {
		c.t.Fatal(err)
	}
}

func (c cleanupEnv) add() string {
	c.t.Helper()
	r := c.uploadFile(c.root, png)
	want(c.t, r, 201, "ok")
	return decodeInto[struct{ URL string }](c.t, r).URL
}

func (c cleanupEnv) clean() {
	c.t.Helper()
	attachment.Cleanup(context.Background(), zap.NewNop(), db.New(c.pool), c.cfg)
}

// age backdates every unused mark by days.
func (c cleanupEnv) age(days int) {
	c.t.Helper()
	c.exec("UPDATE attachment.attachments SET unused_since = unused_since - make_interval(days => $1)", days)
}

// published sets the last Publish to daysAgo.
func (c cleanupEnv) published(daysAgo int) {
	c.t.Helper()
	c.exec("UPDATE content.publish_state SET published_at = now() - make_interval(days => $1)", daysAgo)
}

// expire makes every Unused Attachment old enough to delete, then cleans.
func (c cleanupEnv) expire() {
	c.t.Helper()
	c.clean()
	c.age(8)
	c.published(0)
	c.clean()
}

func (c cleanupEnv) recorded(url string) bool {
	c.t.Helper()
	var ok bool
	if err := c.pool.QueryRow(context.Background(), "SELECT EXISTS (SELECT 1 FROM attachment.attachments WHERE key = $1)",
		path.Base(url)).Scan(&ok); err != nil {
		c.t.Fatal(err)
	}
	return ok
}

// deleted lists the object paths storage was asked to delete.
func (c cleanupEnv) deleted() []string {
	c.f.mu.Lock()
	defer c.f.mu.Unlock()
	var out []string
	for _, o := range c.f.objects {
		if p, ok := strings.CutPrefix(o.path, "DELETE "); ok {
			out = append(out, path.Base(p))
		}
	}
	return out
}

func TestCleanupKeepsUsedAttachments(t *testing.T) {
	c := newCleanupEnv(t)
	cover, body, draft := c.add(), c.add(), c.add()
	b := ready()
	b["title"], b["cover_image_url"], b["cover_image_alt"] = "cleanup ready", cover, "alt"
	b["body"] = "![x](" + body + ")"
	delete(b, "status")
	id := createBlog(t, c.testEnv, c.root, b).ID
	patchBlog(t, c.testEnv, c.root, id, map[string]any{"status": "ready"})
	createBlog(t, c.testEnv, c.root, map[string]any{"title": "cleanup draft", "body": draft})

	c.expire()
	for _, u := range []string{cover, body, draft} {
		if !c.recorded(u) {
			t.Fatalf("used Attachment %s removed", u)
		}
	}
	if d := c.deleted(); len(d) != 0 {
		t.Fatalf("deleted %v", d)
	}
}

func TestCleanupWaitsForAgeAndPublish(t *testing.T) {
	c := newCleanupEnv(t)
	u := c.add()
	c.clean()

	c.age(6)
	c.published(0)
	c.clean()
	if !c.recorded(u) {
		t.Fatal("removed before 7 days")
	}

	c.age(2)       // unused for 8 days
	c.published(9) // last Publish was before that
	c.clean()
	if !c.recorded(u) {
		t.Fatal("removed without a Publish since")
	}

	c.published(0)
	c.clean()
	if c.recorded(u) || !slices.Equal(c.deleted(), []string{path.Base(u)}) {
		t.Fatalf("not removed, deleted %v", c.deleted())
	}
}

// Used and dropped again between two runs must still start over.
func TestCleanupStartsOverAfterReuse(t *testing.T) {
	c := newCleanupEnv(t)
	u := c.add()
	c.clean()
	c.age(8)
	id := createBlog(t, c.testEnv, c.root, map[string]any{"title": "cleanup reuse"}).ID
	patchBlog(t, c.testEnv, c.root, id, map[string]any{"body": u})
	patchBlog(t, c.testEnv, c.root, id, map[string]any{"body": ""})
	c.published(0)
	c.clean()
	if !c.recorded(u) {
		t.Fatal("reused Attachment removed")
	}
	c.expire()
	if c.recorded(u) {
		t.Fatal("not removed after it expired again")
	}
}

// A reuse that lands while earlier deletions are still running also starts over.
func TestCleanupReuseDuringRun(t *testing.T) {
	c := newCleanupEnv(t)
	first, second := c.add(), c.add()
	id := createBlog(t, c.testEnv, c.root, map[string]any{"title": "cleanup during run"}).ID
	c.clean()
	c.age(8)
	c.exec("UPDATE attachment.attachments SET unused_since = unused_since - interval '1 hour' WHERE key = $1", path.Base(first))
	c.published(0)
	c.f.onDelete = func() {
		for _, body := range []string{second, ""} {
			c.do("PATCH", blogsPath+"/"+id, c.root, map[string]any{"body": body})
		}
	}
	c.clean()
	if c.recorded(first) || !c.recorded(second) {
		t.Fatalf("first recorded=%v second recorded=%v", c.recorded(first), c.recorded(second))
	}
}

func TestCleanupStorageFailure(t *testing.T) {
	c := newCleanupEnv(t)
	bad, good := c.add(), c.add()
	c.f.failKey = path.Base(bad)
	c.expire()
	if !c.recorded(bad) || c.recorded(good) {
		t.Fatalf("bad recorded=%v good recorded=%v", c.recorded(bad), c.recorded(good))
	}
	c.f.failKey = ""
	c.clean()
	if c.recorded(bad) {
		t.Fatal("failed deletion not retried")
	}
}

func TestCleanupUnconfigured(t *testing.T) {
	c := newCleanupEnv(t)
	u := c.add()
	c.cfg.Bucket = ""
	c.expire()
	if !c.recorded(u) || len(c.deleted()) != 0 {
		t.Fatal("unconfigured cleanup did something")
	}
}

func TestCleanupRunsAtStartupAndStops(t *testing.T) {
	c := newCleanupEnv(t)
	u := c.add()
	c.clean()
	c.age(8)
	c.published(0)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		attachment.CleanupEvery(ctx, zap.NewNop(), db.New(c.pool), c.cfg, time.Hour)
		close(done)
	}()
	for start := time.Now(); c.recorded(u); time.Sleep(20 * time.Millisecond) {
		if time.Since(start) > 5*time.Second {
			t.Fatal("no cleanup at startup")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("did not stop")
	}
}
