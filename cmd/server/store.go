package main

import (
	"context"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/Ad-Astra-Sols/ScopeGaurd/internal/collector"
	"github.com/Ad-Astra-Sols/ScopeGaurd/internal/policy"
	"github.com/Ad-Astra-Sols/ScopeGaurd/internal/vault"
	"log/slog"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

//go:embed schema.sql
var schema string

type Item = policy.Item
type Event struct {
	ID, At, Change, Ack string
	Before, After       Item
}
type Observation struct{ At, Source string }
type State struct {
	WarningCount          int
	Activity              map[string][]Observation
	Items                 map[string]Item
	Events                []Event
	Accounts, Warnings    []string
	Last, Error, Delivery string
}
type server struct {
	sync.Mutex
	db               *sql.DB
	box              cipher.AEAD
	api              *collector.API
	cfg              collector.Config
	state            State
	running, pending bool
	ctx              context.Context
	wg               sync.WaitGroup
	pass             [32]byte
	sessions         map[string]time.Time
	nonces           map[string]time.Time
	attempts         []time.Time
	origin           string
	next             time.Time
}

func stamp() string { return time.Now().UTC().Format(time.RFC3339) }
func must(e error) {
	if e != nil {
		panic(e)
	}
}
func localSecret(dir, name string) string {
	p := filepath.Join(dir, name)
	b, e := os.ReadFile(p)
	if os.IsNotExist(e) {
		b = []byte(hex.EncodeToString(randBytes(32)))
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		must(err)
		_, err = f.Write(b)
		closeErr := f.Close()
		must(err)
		must(closeErr)
	} else {
		must(e)
	}
	if len(b) == 0 {
		panic("empty local secret file: " + name)
	}
	return string(b)
}
func randBytes(n int) []byte { buf := make([]byte, n); _, e := rand.Read(buf); must(e); return buf }
func open(ctx context.Context, dir, origin string) *server {
	must(os.MkdirAll(dir, 0700))
	master := os.Getenv("APP_MASTER_KEY")
	if master == "" {
		master = localSecret(dir, "master.key")
	}
	key, e := hex.DecodeString(master)
	must(e)
	box, e := vault.New(key)
	must(e)
	pass := os.Getenv("ADMIN_PASSWORD")
	if pass == "" {
		pass = localSecret(dir, "admin.password")
		slog.Info("Local admin password file", "path", filepath.Join(dir, "admin.password"))
	}
	db, e := sql.Open("sqlite", filepath.Join(dir, "audit.db"))
	must(e)
	db.SetMaxOpenConns(1)
	_, e = db.Exec("PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000;")
	must(e)
	var version int
	must(db.QueryRow("PRAGMA user_version").Scan(&version))
	if version == 0 {
		_, e = db.Exec(schema)
		must(e)
	} else if version != 1 {
		panic("unknown schema")
	}
	s := &server{db: db, box: box, ctx: ctx, origin: origin, api: collector.New(), sessions: map[string]time.Time{}, nonces: map[string]time.Time{}, pass: sha256.Sum256([]byte(pass))}
	s.state.Items = map[string]Item{}
	var b []byte
	if e = db.QueryRow("SELECT sealed FROM credentials WHERE id=1").Scan(&b); e == nil {
		plain, e := box.Open(nil, nil, b, nil)
		must(e)
		must(json.Unmarshal(plain, &s.cfg))
	} else if e != sql.ErrNoRows {
		must(e)
	}
	if e = db.QueryRow("SELECT data FROM state WHERE id=1").Scan(&b); e == nil {
		must(json.Unmarshal(b, &s.state))
	} else if e != sql.ErrNoRows {
		must(e)
	}
	if s.state.Activity == nil {
		s.state.Activity = map[string][]Observation{}
	}
	s.schedule()
	return s
}
func (s *server) schedule() {
	last, _ := time.Parse(time.RFC3339, s.state.Last)
	s.next = last.Add(time.Duration(s.cfg.Hours) * time.Hour)
}
func (s *server) save(snapshot bool) error {
	b, e := json.Marshal(s.state)
	if e != nil {
		return e
	}
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("REPLACE INTO state VALUES(1,?)", b); e != nil {
		return e
	}
	if snapshot {
		items, _ := json.Marshal(s.state.Items)
		if _, e = tx.Exec("INSERT INTO snapshots(scanned,data) VALUES(?,?)", s.state.Last, items); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (s *server) event(a, b Item, change string) {
	s.state.Events = append(s.state.Events, Event{rand.Text(), stamp(), change, "", a, b})
}
func (s *server) put(i Item) {
	old := s.state.Items[i.ID]
	if old.First != "" {
		i.First = old.First
	}
	if i.First == "" {
		i.First = stamp()
	}
	if i.Last != "" && i.Last != old.Last {
		samples := append([]Observation{{i.Last, i.Source}}, s.state.Activity[i.ID]...)
		s.state.Activity[i.ID] = samples[:min(50, len(samples))]
	}
	i = policy.Score(i, time.Now().UTC())
	for _, change := range policy.Diff(old, i) {
		s.event(old, i, change)
	}
	s.state.Items[i.ID] = i
}
func (s *server) merge(r collector.Result) {
	seen := map[string]bool{}
	for _, i := range r.Items {
		old := s.state.Items[i.ID]
		i.Note = old.Note
		if i.Status == "Unverified" && old.ID != "" {
			i.Permissions = old.Permissions
		}
		if old.Last > i.Last && (old.Source == "Webhook" || old.Source == "Heuristic" || len(r.Warnings) > 0) {
			i.Last = old.Last
			i.Source = old.Source
		}
		s.put(i)
		seen[i.ID] = true
	}
	for k, i := range s.state.Items {
		if seen[k] {
			continue
		}
		if i.Source == "Manual" {
			s.put(i)
			continue
		}
		if len(r.Warnings) > 0 {
			i.Status = "Unverified"
			s.put(i)
			continue
		}
		delete(s.state.Items, k)
		s.event(i, i, "Removed")
	}
	s.state.Accounts = r.Accounts
	s.state.Warnings = r.Warnings
	s.state.WarningCount = r.WarningCount
}
func (s *server) start() {
	if s.cfg.Key == "" {
		return
	}
	if s.running {
		s.pending = true
		return
	}
	s.running = true
	s.wg.Add(1)
	go func(c collector.Config) {
		defer s.wg.Done()
		ctx, cancel := context.WithTimeout(s.ctx, 45*time.Minute)
		defer cancel()
		r, e := s.api.Scan(ctx, c)
		s.Lock()
		defer s.Unlock()
		// A shutdown is not a completed scan. Leave the previous schedule intact.
		if s.ctx.Err() != nil {
			s.running = false
			return
		}
		s.state.Last = stamp()
		s.state.Error = ""
		if e != nil {
			s.state.Error = e.Error()
		} else {
			s.merge(r)
		}
		s.schedule()
		s.running = false
		if err := s.save(e == nil); err != nil {
			s.state.Error = "Database save failed"
			e = err
			slog.Error("scan save failed")
		}
		slog.Info("scan finished", "items", len(r.Items), "warnings", r.WarningCount, "success", e == nil)
		if s.pending && s.ctx.Err() == nil {
			s.pending = false
			s.start()
		}
	}(s.cfg)
}
func (s *server) configure(ctx context.Context, c collector.Config) error {
	if c.Hours < 1 || c.Hours > 720 {
		return fmt.Errorf("Choose an interval from 1 to 720 hours.")
	}
	slug, e := s.api.Verify(ctx, c)
	if e != nil {
		return e
	}
	c.Slug = slug
	s.Lock()
	defer s.Unlock()
	if s.running {
		return fmt.Errorf("Wait for the scan to finish.")
	}
	b, _ := json.Marshal(c)
	_, e = s.db.Exec("REPLACE INTO credentials VALUES(1,?)", s.box.Seal(nil, nil, b, nil))
	if e != nil {
		return fmt.Errorf("Could not save configuration.")
	}
	s.cfg = c
	s.start()
	return nil
}
func (s *server) tick() {
	s.Lock()
	defer s.Unlock()
	// Re-evaluate review deadlines even during GitHub outages.
	if len(s.state.Items) > 0 {
		changed := false
		for _, i := range s.state.Items {
			current := policy.Score(i, time.Now().UTC())
			if !slices.Equal(current.Flags, i.Flags) {
				s.put(i)
				changed = true
			}
		}
		if changed {
			if err := s.save(false); err != nil {
				slog.Error("deadline update failed")
			}
		}
	}
	if !s.running && time.Now().After(s.next) {
		s.start()
	}
	for k, t := range s.sessions {
		if time.Now().After(t) {
			delete(s.sessions, k)
		}
	}
	for k, t := range s.nonces {
		if time.Now().After(t) {
			delete(s.nonces, k)
		}
	}
	s.attempts = slices.DeleteFunc(s.attempts, func(t time.Time) bool { return time.Since(t) > time.Minute })
}
