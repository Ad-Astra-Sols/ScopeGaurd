package main

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"github.com/Ad-Astra-Sols/ScopeGaurd/internal/collector"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestConnection(t *testing.T) {
	t.Setenv("ADMIN_PASSWORD", "test-password")
	t.Setenv("APP_MASTER_KEY", "")
	dir := t.TempDir()
	origin := "https://audit.example"
	s := open(t.Context(), dir, origin)
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	secret := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	var write atomic.Bool
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app":
			access := "read"
			if write.Load() {
				access = "write"
			}
			fmt.Fprintf(w, `{"id":99,"slug":"test-app","permissions":{"contents":"%s"}}`, access)
		case "/app/installations":
			fmt.Fprint(w, `[{"id":2,"app_slug":"test-app","account":{"login":"me"},"permissions":{"contents":"read"}}]`)
		case "/app/installations/2/access_tokens":
			fmt.Fprint(w, `{"token":"mock-token"}`)
		case "/installation/repositories":
			fmt.Fprint(w, `{"repositories":[]}`)
		case "/app-manifests/test/conversions":
			json.NewEncoder(w).Encode(map[string]any{"id": 99, "pem": secret})
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer mock.Close()
	s.api.Base = mock.URL
	var cookie *http.Cookie
	request := func(path, body string, status int) string {
		method := "GET"
		if body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, origin+path, strings.NewReader(body))
		r.Header.Set("Origin", origin)
		if body != "csrf" {
			r.Header.Set("X-Audit", "1")
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		s.routes().ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: wanted %d got %d", path, status, w.Code)
		}
		if cookies := w.Result().Cookies(); len(cookies) > 0 {
			cookie = cookies[0]
			if !cookie.HttpOnly || !cookie.Secure {
				t.Fatal("cookie flags")
			}
		}
		return w.Body.String()
	}
	request("/api/state", "", 401)
	request("/api/login", "csrf", 403)
	request("/api/login", `"wrong"`, 400)
	request("/api/login", `"test-password"`, 200)
	request("/api/scan", "csrf", 403)
	request("/callback?code=test&state=unknown", "", 400)
	nonce := strings.TrimSpace(request("/api/manifest", "{}", 200))
	callback := "/callback?code=test&state=" + strings.Trim(nonce, "\"")
	request(callback, "", 303)
	s.wg.Wait()
	request(callback, "", 400)
	cfg := collector.Config{ID: "99", Key: secret, Secret: "sensitive-hook", Hours: 12}
	body, _ := json.Marshal(cfg)
	write.Store(true)
	request("/api/settings", string(body), 400)
	write.Store(false)
	request("/api/settings", string(body), 200)
	s.wg.Wait()
	request("/api/update", `{"Action":"remove","ID":"me/GitHub App/2"}`, 400)
	request("/api/update", `{"Action":"add","Account":"me","Name":"manual","Kind":"Classic PAT"}`, 200)
	state := request("/api/state", "", 200)
	if strings.Contains(state, "PRIVATE KEY") || strings.Contains(state, cfg.Secret) || !strings.Contains(state, "test-app") || !strings.Contains(state, "manual") {
		t.Fatal("state incorrect")
	}
	var b []byte
	must(s.db.QueryRow("SELECT sealed FROM credentials").Scan(&b))
	if bytes.Contains(b, []byte(cfg.Secret)) {
		t.Fatal("plaintext secret")
	}
	request("/webhooks/github", "{}", 403)
	request("/api/logout", "{}", 200)
	request("/api/state", "", 401)
	s.db.Close()
	s = open(t.Context(), dir, origin)
	defer s.db.Close()
	if s.cfg.Key != secret || s.cfg.Secret != cfg.Secret || len(s.state.Items) != 2 {
		t.Fatal("restart")
	}
	s.merge(collector.Result{Warnings: []string{"missing"}})
	if len(s.state.Items) != 2 {
		t.Fatal("partial scan lost data")
	}
	s.merge(collector.Result{})
	if len(s.state.Items) != 1 {
		t.Fatal("manual record lost")
	}
}
