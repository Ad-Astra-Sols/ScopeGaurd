package collector

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Config struct {
	ID, Key, Secret, Slug string
	Hours                 int
}
type Obj = map[string]any
type entry struct {
	tag  string
	data []byte
	more bool
}
type API struct {
	Base             string
	client           http.Client
	mu               sync.Mutex
	cache            map[string]entry
	remaining, limit string
	reset            int64
}

func New() *API {
	return &API{Base: "https://api.github.com", client: http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, cache: map[string]entry{}}
}
func (a *API) Budget() Obj {
	a.mu.Lock()
	defer a.mu.Unlock()
	return Obj{"Remaining": a.remaining, "Limit": a.limit, "Reset": a.reset}
}
func jwt(c Config) (string, error) {
	block, _ := pem.Decode([]byte(c.Key))
	bad := errors.New("Use a GitHub App RSA private key in PEM format and a numeric App ID.")
	if _, e := strconv.ParseUint(c.ID, 10, 64); e != nil || block == nil {
		return "", bad
	}
	key, e := x509.ParsePKCS1PrivateKey(block.Bytes)
	if e != nil {
		v, _ := x509.ParsePKCS8PrivateKey(block.Bytes)
		key, _ = v.(*rsa.PrivateKey)
	}
	if key == nil || key.N.BitLen() < 2048 {
		return "", bad
	}
	enc := base64.RawURLEncoding.EncodeToString
	now := time.Now().Unix()
	data := enc([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + enc(fmt.Appendf(nil, `{"iat":%d,"exp":%d,"iss":"%s"}`, now-60, now+480, c.ID))
	h := sha256.Sum256([]byte(data))
	s, e := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, h[:])
	return data + "." + enc(s), e
}

type conn struct {
	*API
	ctx         context.Context
	auth, scope string
}

func (c conn) call(path string, post Obj, v any) (bool, error) {
	method := "GET"
	var body []byte
	if post != nil {
		method = "POST"
		body, _ = json.Marshal(post)
	}
	req, e := http.NewRequestWithContext(c.ctx, method, c.Base+path, bytes.NewReader(body))
	if e != nil {
		return false, e
	}
	if c.auth != "" {
		req.Header.Set("Authorization", "Bearer "+c.auth)
	}
	req.Header.Set("Content-Type", "application/json")
	key := c.scope + path
	c.mu.Lock()
	cached := c.cache[key]
	reset := c.reset
	c.mu.Unlock()
	if reset > time.Now().Unix() {
		return false, errors.New("GitHub rate limit reached. Retry after " + time.Unix(reset, 0).UTC().String())
	}
	if cached.tag != "" {
		req.Header.Set("If-None-Match", cached.tag)
	}
	res, e := c.client.Do(req)
	if e != nil {
		return false, errors.New("Could not reach GitHub")
	}
	defer res.Body.Close()
	h := res.Header
	c.mu.Lock()
	c.remaining = h.Get("X-RateLimit-Remaining")
	c.limit = h.Get("X-RateLimit-Limit")
	if c.remaining == "0" {
		c.reset, _ = strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64)
	}
	if n, _ := strconv.Atoi(h.Get("Retry-After")); n > 0 || res.StatusCode == 429 {
		c.reset = time.Now().Unix() + int64(max(n, 60))
	}
	c.mu.Unlock()
	more := strings.Contains(h.Get("Link"), `rel="next"`)
	var data []byte
	if res.StatusCode == 304 {
		data = cached.data
		more = cached.more
	} else {
		if res.StatusCode/100 != 2 {
			return false, fmt.Errorf("GitHub HTTP %d", res.StatusCode)
		}
		data, e = io.ReadAll(io.LimitReader(res.Body, 16<<20))
		if e != nil {
			return false, e
		}
		if tag := h.Get("ETag"); tag != "" && method == "GET" && len(data) < 256000 && !strings.Contains(path, "/contents/") {
			c.mu.Lock()
			if len(c.cache) >= 512 {
				clear(c.cache)
			}
			c.cache[key] = entry{tag, data, more}
			c.mu.Unlock()
		}
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	return more, dec.Decode(v)
}
func (c conn) list(path, field string) (out []Obj, err error) {
	for page := 1; ; page++ {
		var raw json.RawMessage
		more, e := c.call(path+fmt.Sprintf("?per_page=100&page=%d", page), nil, &raw)
		if e != nil {
			return nil, e
		}
		if field != "" {
			var m map[string]json.RawMessage
			json.Unmarshal(raw, &m)
			raw = m[field]
		}
		var part []Obj
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if e = dec.Decode(&part); e != nil {
			return nil, errors.New("Unexpected GitHub response")
		}
		out = append(out, part...)
		if !more {
			return out, nil
		}
	}
}
func (a *API) Verify(ctx context.Context, c Config) (string, error) {
	tok, e := jwt(c)
	if e != nil {
		return "", e
	}
	var o Obj
	if _, e = (conn{a, ctx, tok, c.ID}).call("/app", nil, &o); e != nil {
		return "", fmt.Errorf("App verification failed (%v). Check the ID and key.", e)
	}
	if obj(o, "permissions") == nil || str(o, "slug") == "" {
		return "", errors.New("GitHub did not return app permissions.")
	}
	for _, v := range obj(o, "permissions") {
		if v != "read" && v != "none" {
			return "", errors.New("Use a dedicated app with read-only permissions.")
		}
	}
	return str(o, "slug"), nil
}
func (a *API) Convert(ctx context.Context, code string) (Config, error) {
	var o Obj
	_, e := (conn{API: a, ctx: ctx}).call("/app-manifests/"+code+"/conversions", Obj{}, &o)
	return Config{ID: str(o, "id"), Key: str(o, "pem"), Hours: 24}, e
}
func str(o Obj, k string) string {
	if o[k] == nil {
		return ""
	}
	return fmt.Sprint(o[k])
}
func obj(o Obj, k string) Obj { v, _ := o[k].(Obj); return v }
