package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/Lev1reG/levireg-core/internal/auth"
	"github.com/Lev1reG/levireg-core/internal/handler"
	"github.com/Lev1reG/levireg-core/internal/storage"
)

const attachmentsPath = "/api/v1/attachments"

var (
	png  = []byte("\x89PNG\r\n\x1a\n0000")
	jpeg = []byte("\xff\xd8\xff\xe00000")
	gif  = []byte("GIF89a0000")
	webp = []byte("RIFF0000WEBPVP8 ")
)

type object struct {
	path     string
	header   http.Header
	body     []byte
	recorded bool
}

// fakeR2 is an S3-compatible endpoint that answers every PUT with status.
type fakeR2 struct {
	mu       sync.Mutex
	objects  []object
	failKey  string // requests for this key get a 500
	onDelete func() // runs once, during the first DELETE
}

func newR2Env(t *testing.T, status int) (*testEnv, *fakeR2, storage.R2) {
	t.Helper()
	pool := testPool(t)
	f := &fakeR2{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var recorded bool
		_ = pool.QueryRow(context.Background(), "SELECT EXISTS (SELECT 1 FROM attachment.attachments WHERE key = $1)",
			path.Base(r.URL.Path)).Scan(&recorded)
		f.mu.Lock()
		f.objects = append(f.objects, object{r.Method + " " + r.URL.Path, r.Header, body, recorded})
		code := status
		if path.Base(r.URL.Path) == f.failKey {
			code = http.StatusInternalServerError
		}
		var hook func()
		if r.Method == http.MethodDelete {
			hook, f.onDelete = f.onDelete, nil
		}
		f.mu.Unlock()
		if hook != nil {
			hook()
		}
		w.WriteHeader(code)
		// R2 echoes the key id in its error bodies.
		_, _ = io.WriteString(w, "<Error><AWSAccessKeyId>AKIDEXAMPLE</AWSAccessKeyId></Error>")
	}))
	t.Cleanup(s.Close)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM attachment.attachments") })
	cfg := storage.R2{Endpoint: s.URL, Bucket: "bkt", AccessKeyID: "AKIDEXAMPLE", SecretAccessKey: "sekret", PublicBaseURL: "https://assets.example/"}
	return &testEnv{t: t, pool: pool, h: New(zap.NewNop(), ":0", pool, nil, "", cfg).Handler}, f, cfg
}

func form(field, name string, files ...[]byte) (*bytes.Buffer, string) {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for _, data := range files {
		p, _ := w.CreateFormFile(field, name)
		_, _ = p.Write(data)
	}
	_ = w.Close()
	return &b, w.FormDataContentType()
}

func (e *testEnv) upload(token string, body io.Reader, contentType string) resp {
	e.t.Helper()
	req := httptest.NewRequest("POST", attachmentsPath, body)
	req.Header.Set("Content-Type", contentType)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: handler.SessionCookie, Value: token})
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	var r resp
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		e.t.Fatalf("bad body %q: %v", rec.Body.String(), err)
	}
	r.Status, r.Raw = rec.Code, rec.Body.Bytes()
	return r
}

func (e *testEnv) uploadFile(token string, data []byte) resp {
	e.t.Helper()
	body, ct := form("file", "photo.png", data)
	return e.upload(token, body, ct)
}

func TestUploadAttachment(t *testing.T) {
	e, f, _ := newR2Env(t, 200)
	root := superadmin(e)

	for _, c := range []struct {
		data      []byte
		mime, ext string
	}{{png, "image/png", ".png"}, {jpeg, "image/jpeg", ".jpg"}, {gif, "image/gif", ".gif"}, {webp, "image/webp", ".webp"}} {
		f.objects = nil
		r := e.uploadFile(root, c.data)
		want(t, r, 201, "ok")
		u := decodeInto[struct{ URL string }](t, r).URL
		key := path.Base(u)
		if u != "https://assets.example/"+key || path.Ext(key) != c.ext || len(key) < 30 || strings.Contains(key, "photo") {
			t.Fatalf("url = %q", u)
		}
		if len(f.objects) != 1 {
			t.Fatalf("storage got %d requests", len(f.objects))
		}
		o := f.objects[0]
		if o.path != "PUT /bkt/"+key || !bytes.Equal(o.body, c.data) || !o.recorded ||
			o.header.Get("Content-Type") != c.mime ||
			o.header.Get("Cache-Control") != "public, max-age=31536000, immutable" ||
			!strings.HasPrefix(o.header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/") {
			t.Fatalf("stored %s recorded=%v %v", o.path, o.recorded, o.header)
		}
	}
}

func TestUploadAttachmentAccess(t *testing.T) {
	e, f, _ := newR2Env(t, 200)
	e.seed("alice", auth.RoleMember, true)
	want(t, e.uploadFile("", png), 401, "unauthorized")
	want(t, e.uploadFile(e.token("alice"), png), 403, "forbidden")
	if len(f.objects) != 0 {
		t.Fatal("refused upload reached storage")
	}
}

func TestUploadAttachmentValidation(t *testing.T) {
	e, f, _ := newR2Env(t, 200)
	root := superadmin(e)

	sized := func(n int) []byte { return append(bytes.Clone(png), make([]byte, n-len(png))...) }
	want(t, e.uploadFile(root, sized(5<<20)), 201, "ok")
	f.objects = nil

	for name, data := range map[string][]byte{
		"svg":        []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script/></svg>`),
		"mislabeled": []byte("just text in a .png"),
		"empty":      {},
		"too big":    sized(5<<20 + 1),
		"huge body":  sized(7 << 20),
	} {
		t.Run(name, func(t *testing.T) { wantField(t, e.uploadFile(root, data), "file") })
	}
	two, ct := form("file", "a.png", png, png)
	wantField(t, e.upload(root, two, ct), "file")
	other, ct := form("image", "a.png", png)
	wantField(t, e.upload(root, other, ct), "file")
	want(t, e.upload(root, strings.NewReader("{}"), "application/json"), 400, "bad_request")
	if len(f.objects) != 0 {
		t.Fatal("invalid upload reached storage")
	}
}

func TestUploadAttachmentStorageFailures(t *testing.T) {
	_, _, ok := newR2Env(t, 200)
	refusing, _, refused := newR2Env(t, 403)
	down := refused
	down.Endpoint = "http://127.0.0.1:1"
	unconfigured := ok
	unconfigured.SecretAccessKey = ""

	root := superadmin(refusing)
	for name, cfg := range map[string]storage.R2{"refusing": refused, "unreachable": down, "unconfigured": unconfigured, "zero": {}} {
		t.Run(name, func(t *testing.T) {
			core, logs := observer.New(zap.DebugLevel)
			e := &testEnv{t: t, h: New(zap.New(core), ":0", refusing.pool, nil, "", cfg).Handler}
			r := e.uploadFile(root, png)
			want(t, r, 502, "upload_failed")
			seen := string(r.Raw)
			for _, l := range logs.All() {
				b, _ := json.Marshal(l.ContextMap())
				seen += l.Message + string(b)
			}
			for _, secret := range []string{"sekret", "AKIDEXAMPLE"} {
				if strings.Contains(seen, secret) {
					t.Fatalf("credential leaked: %s", seen)
				}
			}
		})
	}
}

// slowReader trickles the body so it outlasts the server's ReadTimeout.
type slowReader struct{ r io.Reader }

func (s slowReader) Read(p []byte) (int, error) {
	time.Sleep(100 * time.Millisecond)
	return s.r.Read(p[:min(len(p), 64)])
}

func TestUploadAttachmentSlowConnection(t *testing.T) {
	e, _, cfg := newR2Env(t, 200)
	root := superadmin(e)
	s := httptest.NewUnstartedServer(nil)
	srv := New(zap.NewNop(), ":0", e.pool, nil, "", cfg)
	srv.ReadTimeout, srv.WriteTimeout = 300*time.Millisecond, 300*time.Millisecond
	s.Config = srv
	s.Start()
	defer s.Close()

	body, ct := form("file", "a.png", png) // ~200 bytes, so ~0.5s at 64 bytes per 100ms
	req, _ := http.NewRequest("POST", s.URL+attachmentsPath, slowReader{body})
	req.Header.Set("Content-Type", ct)
	req.AddCookie(&http.Cookie{Name: handler.SessionCookie, Value: root})
	res, err := s.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 201 {
		t.Fatalf("status = %d", res.StatusCode)
	}
}

// A recorder cannot show whether the client gets the answer while still sending.
func TestUploadAttachmentFarTooBigOverTheNetwork(t *testing.T) {
	e, _, _ := newR2Env(t, 200)
	root := superadmin(e)
	s := httptest.NewServer(e.h)
	defer s.Close()

	body, ct := form("file", "a.png", append(bytes.Clone(png), make([]byte, 30<<20)...))
	req, _ := http.NewRequest("POST", s.URL+attachmentsPath, body)
	req.Header.Set("Content-Type", ct)
	req.AddCookie(&http.Cookie{Name: handler.SessionCookie, Value: root})
	res, err := s.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 422 {
		t.Fatalf("status = %d", res.StatusCode)
	}
}
