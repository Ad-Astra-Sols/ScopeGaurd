package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"fmt"
	"github.com/Ad-Astra-Sols/ScopeGaurd/internal/collector"
	"github.com/Ad-Astra-Sols/ScopeGaurd/internal/policy"
	"github.com/Ad-Astra-Sols/ScopeGaurd/internal/webhook"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"
)

//go:embed all:dist
var files embed.FS

func send(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, msg string) { http.Error(w, msg, 400) }
func read(r *http.Request, v any) bool       { return json.NewDecoder(r.Body).Decode(v) == nil }
func (s *server) routes() http.Handler {
	root, _ := fs.Sub(files, "dist")
	static := http.FileServer(http.FS(root))
	api := http.NewServeMux()
	api.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		s.Lock()
		defer s.Unlock()
		c := s.cfg
		fp := ""
		if c.Key != "" {
			fp = fmt.Sprintf("%x", sha256.Sum256([]byte(c.Key)))[:12]
		}
		send(w, collector.Obj{"ID": c.ID, "Slug": c.Slug, "Fingerprint": fp, "Webhook": c.Secret != "", "Hours": c.Hours, "Data": s.state, "Running": s.running, "Budget": s.api.Budget()})
	})
	api.HandleFunc("POST /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var c collector.Config
		if !read(r, &c) {
			fail(w, "Invalid settings")
			return
		}
		s.Lock()
		if c.Key == "" && s.cfg.ID == c.ID {
			c.Key = s.cfg.Key
		}
		if c.Secret == "" {
			c.Secret = s.cfg.Secret
		} else if c.Secret == "-" {
			c.Secret = ""
		}
		s.Unlock()
		if e := s.configure(r.Context(), c); e != nil {
			fail(w, e.Error())
			return
		}
		send(w, true)
	})
	api.HandleFunc("POST /api/scan", func(w http.ResponseWriter, r *http.Request) { s.Lock(); defer s.Unlock(); s.start(); send(w, true) })
	api.HandleFunc("POST /api/manifest", func(w http.ResponseWriter, r *http.Request) {
		s.Lock()
		defer s.Unlock()
		nonce := rand.Text()
		s.nonces[nonce] = time.Now().Add(time.Hour)
		send(w, nonce)
	})
	api.HandleFunc("GET /callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		nonce := q.Get("state")
		code := q.Get("code")
		s.Lock()
		expiry := s.nonces[nonce]
		delete(s.nonces, nonce)
		s.Unlock()
		if time.Now().After(expiry) || !regexp.MustCompile("^[a-zA-Z0-9_-]+$").MatchString(code) {
			fail(w, "Setup expired. Return to Settings and retry.")
			return
		}
		c, e := s.api.Convert(r.Context(), code)
		if e == nil {
			e = s.configure(r.Context(), c)
		}
		if e != nil {
			fail(w, "Could not complete setup. Generate a new private key on GitHub and use manual setup.")
			return
		}
		http.Redirect(w, r, "/#settings", 303)
	})
	api.HandleFunc("POST /api/update", s.update)
	api.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		s.Lock()
		defer s.Unlock()
		cookie, _ := r.Cookie("scopegaurd_session")
		delete(s.sessions, cookie.Value)
		send(w, true)
	})
	u, e := url.Parse(s.origin)
	must(e)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self' https://github.com")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
		switch r.URL.Path {
		case "/healthz":
			fmt.Fprint(w, "ok")
			return
		case "/webhooks/github":
			s.hook(w, r)
			return
		}
		if r.Host != u.Host {
			http.Error(w, "Use "+s.origin, 403)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/callback" {
			static.ServeHTTP(w, r)
			return
		}
		if r.Method != "GET" && (r.Header.Get("Origin") != s.origin || r.Header.Get("X-Audit") != "1") {
			http.Error(w, "Origin rejected", 403)
			return
		}
		if r.URL.Path == "/api/login" && r.Method == "POST" {
			var password string
			if !read(r, &password) {
				fail(w, "Enter a password")
				return
			}
			s.Lock()
			defer s.Unlock()
			if len(s.attempts) >= 10 {
				http.Error(w, "Try again in a minute", 429)
				return
			}
			hash := sha256.Sum256([]byte(password))
			if subtle.ConstantTimeCompare(hash[:], s.pass[:]) != 1 {
				s.attempts = append(s.attempts, time.Now())
				fail(w, "Incorrect password")
				return
			}
			id := rand.Text()
			s.sessions[id] = time.Now().Add(12 * time.Hour)
			http.SetCookie(w, &http.Cookie{Name: "scopegaurd_session", Value: id, Path: "/", HttpOnly: true, Secure: u.Scheme == "https", SameSite: http.SameSiteLaxMode})
			send(w, true)
			return
		}
		cookie, _ := r.Cookie("scopegaurd_session")
		s.Lock()
		ok := cookie != nil && time.Now().Before(s.sessions[cookie.Value])
		s.Unlock()
		if !ok {
			http.Error(w, "Sign in required", 401)
			return
		}
		api.ServeHTTP(w, r)
	})
}
func (s *server) update(w http.ResponseWriter, r *http.Request) {
	var x struct {
		Action, ID, Name, Account, Kind string
		Note                            policy.Note
	}
	if !read(r, &x) || x.Note.Days < 0 || x.Note.Days > 3650 {
		fail(w, "Invalid details")
		return
	}
	s.Lock()
	defer s.Unlock()
	switch x.Action {
	case "ack":
		for k, e := range s.state.Events {
			if e.ID == x.ID {
				s.state.Events[k].Ack = stamp()
			}
		}
	case "add":
		if strings.TrimSpace(x.Name) == "" || strings.TrimSpace(x.Account) == "" {
			fail(w, "Enter a name and account")
			return
		}
		link := "https://github.com/settings/"
		switch x.Kind {
		case "OAuth app":
			link += "applications"
		case "Classic PAT":
			link += "tokens"
		case "Personal app":
			link += "installations"
		default:
			fail(w, "Choose a type")
			return
		}
		s.put(Item{ID: rand.Text(), Name: x.Name, Kind: x.Kind, Account: x.Account, Source: "Manual", Note: x.Note, URL: link})
	case "edit", "remove":
		i, ok := s.state.Items[x.ID]
		if !ok {
			fail(w, "Record unavailable")
			return
		}
		if x.Action == "remove" {
			if i.Source != "Manual" {
				fail(w, "Only manual records can be removed")
				return
			}
			delete(s.state.Items, x.ID)
			s.event(i, i, "Removed")
		} else {
			i.Note = x.Note
			s.put(i)
		}
	default:
		fail(w, "Unknown action")
		return
	}
	if s.save(false) != nil {
		fail(w, "Could not save")
		return
	}
	send(w, true)
}
func (s *server) hook(w http.ResponseWriter, r *http.Request) {
	body, e := io.ReadAll(r.Body)
	s.Lock()
	defer s.Unlock()
	if e != nil || r.Method != "POST" || !webhook.Valid(s.cfg.Secret, r.Header.Get("X-Hub-Signature-256"), body) {
		http.Error(w, "Rejected", 403)
		return
	}
	type actor struct{ Login string }
	var x struct {
		Sender       actor
		Installation struct{ Account actor }
		Repository   struct{ Owner actor }
		Check        struct{ App struct{ Slug string } } `json:"check_run"`
	}
	if json.Unmarshal(body, &x) != nil {
		fail(w, "Bad payload")
		return
	}
	s.state.Delivery = stamp()
	switch r.Header.Get("X-GitHub-Event") {
	case "installation", "installation_repositories":
		s.start()
	case "push", "pull_request", "check_run", "deployment", "issue_comment", "workflow_run":
		for _, i := range s.state.Items {
			if i.Kind == "GitHub App" && i.Account == x.Repository.Owner.Login && (i.Name+"[bot]" == x.Sender.Login || i.Name == x.Check.App.Slug) {
				i.Last = stamp()
				i.Source = "Webhook"
				s.put(i)
			}
		}
	}
	if s.save(false) != nil {
		http.Error(w, "Save error", 500)
		return
	}
	w.WriteHeader(204)
}
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dir := os.Getenv("DATA_DIR")
	if dir == "" {
		dir = "data"
	}
	addr := os.Getenv("LISTEN")
	if addr == "" {
		addr = "127.0.0.1:8791"
	}
	origin := strings.TrimRight(os.Getenv("APP_URL"), "/")
	if origin == "" {
		origin = "http://" + addr
	}
	s := open(ctx, dir, origin)
	defer s.db.Close()
	srv := http.Server{Addr: addr, Handler: s.routes(), ReadTimeout: 15 * time.Second, WriteTimeout: 90 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		slog.Info("Audit ready", "url", origin)
		if e := srv.ListenAndServe(); e != http.ErrServerClosed {
			slog.Error(e.Error())
			stop()
		}
	}()
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			s.tick()
		case <-ctx.Done():
			timeout, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			srv.Shutdown(timeout)
			s.wg.Wait()
			return
		}
	}
}
