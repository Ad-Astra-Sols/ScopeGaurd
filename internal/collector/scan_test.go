package collector

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestScan(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	cfg := Config{ID: "123", Key: string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))}
	var hit atomic.Bool
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			t.Error("missing authorization")
		}
		p := r.URL.Path
		if r.Method != "GET" && !strings.HasSuffix(p, "/access_tokens") {
			t.Error("unexpected mutation")
		}
		data := "[]"
		switch p {
		case "/app":
			data = `{"slug":"audit","permissions":{"contents":"read"}}`
		case "/app/installations":
			if r.URL.Query().Get("page") == "1" {
				w.Header().Set("Link", `<next>; rel="next"`)
				data = `[{"id":1,"account":{"login":"lab"},"target_type":"Organization","app_slug":"audit","permissions":{"metadata":"read"}}]`
			} else {
				data = `[{"id":2,"account":{"login":"me"},"target_type":"User","app_slug":"audit","permissions":{"metadata":"read"}}]`
			}
		case "/app/installations/1/access_tokens", "/app/installations/2/access_tokens":
			data = `{"token":"temporary"}`
		case "/installation/repositories":
			if strings.HasSuffix(r.Header.Get("Authorization"), "temporary") {
				data = `{"repositories":[]}`
			}
			if r.Header.Get("If-None-Match") == "v1" {
				hit.Store(true)
				w.WriteHeader(304)
				return
			}
			w.Header().Set("ETag", "v1")
		case "/orgs/lab/installations":
			data = `{"installations":[{"app_slug":"ci","id":4}]}`
		case "/orgs/lab/personal-access-tokens":
			data = `[{"id":10,"token_name":"test","permissions":{"repository":{"contents":"read"}}}]`
		case "/orgs/lab/actions/secrets":
			data = `{"secrets":[{"name":"ABC"}]}`
		default:
			if strings.Contains(p, "permissions") {
				data = "{}"
			}
		}
		fmt.Fprint(w, data)
	}))
	defer mock.Close()
	a := New()
	a.Base = mock.URL
	for range 2 {
		r, e := a.Scan(t.Context(), cfg)
		if e != nil || len(r.Warnings) > 0 || len(r.Items) != 5 || len(r.Accounts) != 2 {
			t.Fatalf("%v %+v", e, r)
		}
	}
	if !hit.Load() {
		t.Fatal("no conditional request")
	}
}
func TestLimit(t *testing.T) {
	m := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", fmt.Sprint(time.Now().Unix()+120))
		w.WriteHeader(403)
	}))
	defer m.Close()
	a := New()
	a.Base = m.URL
	c := conn{API: a, ctx: t.Context()}
	c.list("/", "")
	if _, e := c.list("/", ""); e == nil || !strings.Contains(e.Error(), "rate limit") {
		t.Fatal(e)
	}
}
func TestWorkflow(t *testing.T) {
	data := []byte("permissions: write-all\njobs:\n  a:\n    steps:\n      - uses: vendor/ci@v1\n      - uses: vendor/task@" + strings.Repeat("f", 40) + "\n  b:\n    permissions: {contents: read}\n    uses: vendor/work@main")
	v, e := Workflow(data, false)
	if e != nil || len(v) != 3 || !strings.Contains(strings.Join(v, " "), "Write + unpinned · vendor/ci") {
		t.Fatal(v, e)
	}
}
func TestRepo(t *testing.T) {
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/workflows"):
			fmt.Fprint(w, `{"workflows":[{"id":7,"path":".github/workflows/x.yml"}]}`)
		case strings.Contains(r.URL.Path, "/contents/"):
			fmt.Fprintf(w, `{"content":"%s"}`, base64.StdEncoding.EncodeToString([]byte("jobs: {a: {uses: ci/task@main}}")))
		case strings.HasSuffix(r.URL.Path, "/events"):
			fmt.Fprint(w, `[{"actor":{"login":"ci[bot]"},"created_at":"2026-01-01T00:00:00Z"}]`)
		case strings.HasSuffix(r.URL.Path, "/workflow"):
			fmt.Fprint(w, `{"default_workflow_permissions":"write"}`)
		default:
			fmt.Fprint(w, "{}")
		}
	}))
	defer mock.Close()
	a := New()
	a.Base = mock.URL
	s := scan{conn{API: a, ctx: t.Context()}, &Result{}, "lab", map[string]string{}}
	s.actions("/repos/lab/repo", "lab/repo", "", true)
	s.activity("/repos/lab/repo", "main")
	if len(s.Items) != 2 || len(s.Items[1].Issues) != 1 || s.seen["ci"] == "" {
		t.Fatalf("%+v", s.Result)
	}
}

func TestWarningCount(t *testing.T) {
	s := scan{Result: &Result{}}
	for range 42 {
		s.warn("test", fmt.Errorf("unavailable"))
	}
	if s.WarningCount != 42 || len(s.Warnings) != 30 {
		t.Fatal(s.WarningCount, len(s.Warnings))
	}
}
