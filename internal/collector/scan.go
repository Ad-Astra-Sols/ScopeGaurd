package collector

import (
	"context"
	"encoding/base64"
	"fmt"
	"github.com/Ad-Astra-Sols/ScopeGaurd/internal/policy"
	"go.yaml.in/yaml/v3"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

type Item = policy.Item
type Result struct {
	WarningCount       int
	Items              []Item
	Accounts, Warnings []string
}
type scan struct {
	conn
	*Result
	account string
	seen    map[string]string
}

func (s *scan) warn(path string, e error) {
	s.WarningCount++
	if len(s.Warnings) < 30 {
		s.Warnings = append(s.Warnings, path+" · "+e.Error())
	}
}
func (s *scan) many(p, k string) []Obj {
	v, e := s.list(p, k)
	if e != nil {
		s.warn(p, e)
	}
	return v
}
func (s *scan) one(p string) Obj {
	var o Obj
	if _, e := s.call(p, nil, &o); e != nil {
		s.warn(p, e)
	}
	return o
}
func (s *scan) add(i Item, id string) {
	i.Account = s.account
	i.ID = s.account + "/" + i.Kind + "/" + id
	if i.Last != "" && i.Source == "" {
		i.Source = "Native"
	}
	s.Items = append(s.Items, i)
}
func perms(o Obj) map[string]string {
	m := map[string]string{}
	for k, v := range o {
		switch v := v.(type) {
		case string:
			m[k] = v
		case Obj:
			for k2, v2 := range perms(v) {
				m[k2] = v2
			}
		}
	}
	return m
}
func names(rows []Obj) []string {
	var out []string
	for _, r := range rows {
		out = append(out, str(r, "full_name"))
	}
	slices.Sort(out)
	return out
}
func (a *API) Scan(ctx context.Context, c Config) (r Result, err error) {
	if _, e := a.Verify(ctx, c); e != nil {
		return r, e
	}
	t, _ := jwt(c)
	app := conn{a, ctx, t, c.ID}
	installs, e := app.list("/app/installations", "")
	if e != nil {
		return r, e
	}
	for _, in := range installs {
		id := str(in, "id")
		account := str(obj(in, "account"), "login")
		org := str(in, "target_type") == "Organization"
		r.Accounts = append(r.Accounts, account)
		s := scan{conn{a, ctx, "", c.ID + "/" + id}, &r, account, map[string]string{}}
		grants := perms(obj(in, "permissions"))
		if len(grants) == 0 {
			s.warn(account, fmt.Errorf("missing installation permissions"))
			continue
		}
		for _, access := range grants {
			if access != "read" && access != "none" {
				return r, fmt.Errorf("%s installation has elevated permissions. Use a read-only installation.", account)
			}
		}
		var token Obj
		app.auth, _ = jwt(c)
		if _, e = app.call("/app/installations/"+id+"/access_tokens", Obj{"permissions": grants}, &token); e != nil {
			s.warn(account, e)
			continue
		}
		s.auth = str(token, "token")
		if s.auth == "" {
			s.warn(account, fmt.Errorf("no installation token"))
			continue
		}
		repos := s.many("/installation/repositories", "repositories")
		apps := []Obj{in}
		settings := "https://github.com/settings"
		if org {
			settings = "https://github.com/organizations/" + account + "/settings"
			p := "/orgs/" + account
			if v := s.many(p+"/installations", "installations"); len(v) > 0 {
				apps = v
			}
			s.tokens(p, settings)
			s.actions(p, account, settings, false)
		}
		for _, repo := range repos {
			if ctx.Err() != nil {
				return r, ctx.Err()
			}
			full := str(repo, "full_name")
			p := "/repos/" + full
			web := "https://github.com/" + full + "/settings"
			for _, k := range s.many(p+"/keys", "") {
				access := "read"
				if k["read_only"] == false {
					access = "write"
				}
				s.add(Item{Kind: "Deploy key", Name: str(k, "title"), Scope: "selected", Repos: []string{full}, URL: web + "/keys", Permissions: map[string]string{"contents": access}, Last: str(k, "last_used"), First: str(k, "created_at")}, full+"/"+str(k, "id"))
			}
			s.actions(p, full, web, true)
			s.activity(p, str(repo, "default_branch"))
		}
		for _, v := range apps {
			slug := str(v, "app_slug")
			i := Item{Kind: "GitHub App", Name: slug, Scope: str(v, "repository_selection"), Permissions: perms(obj(v, "permissions")), First: str(v, "created_at"), URL: settings + "/installations/" + str(v, "id"), Status: "Active"}
			if str(v, "suspended_at") != "" {
				i.Status = "Suspended"
			}
			if str(v, "id") == id {
				i.Repos = names(repos)
			}
			if i.Last = s.seen[slug]; i.Last != "" {
				i.Source = "Heuristic"
			}
			s.add(i, str(v, "id"))
		}
	}
	return r, nil
}
func (s *scan) tokens(p, web string) {
	for _, kind := range []string{"Token", "Request"} {
		path := p + "/personal-access-tokens"
		tab := "active"
		if kind == "Request" {
			path = p + "/personal-access-token-requests"
			tab = "pending"
		}
		for _, v := range s.many(path, "") {
			id := str(v, "id")
			i := Item{Kind: kind, Name: str(v, "token_name") + " · " + str(obj(v, "owner"), "login"), Scope: str(v, "repository_selection"), Permissions: perms(obj(v, "permissions")), Last: str(v, "token_last_used_at"), Expires: str(v, "token_expires_at"), First: str(v, "access_granted_at"), URL: web + "/personal-access-tokens/" + tab}
			if v["token_expired"] == true {
				i.Status = "Expired"
			}
			if i.Scope == "selected" {
				i.Repos = names(s.many(path+"/"+id+"/repositories", ""))
			}
			s.add(i, id)
		}
	}
}
func (s *scan) activity(p, branch string) {
	for _, suffix := range []string{"/events", "/pulls?state=all", "/issues/comments", "/deployments", "/commits/" + url.PathEscape(branch) + "/check-runs"} {
		var rows []Obj
		var e error
		if strings.HasSuffix(suffix, "check-runs") {
			var v struct {
				Runs []Obj `json:"check_runs"`
			}
			_, e = s.call(p+suffix, nil, &v)
			rows = v.Runs
		} else {
			_, e = s.call(p+suffix, nil, &rows)
		}
		if e != nil {
			s.warn(p+suffix, e)
			continue
		}
		for _, v := range rows {
			actor := str(obj(v, "app"), "slug")
			at := str(v, "started_at")
			if actor == "" {
				for _, k := range []string{"actor", "user", "creator"} {
					if login := str(obj(v, k), "login"); strings.HasSuffix(login, "[bot]") {
						actor = strings.TrimSuffix(login, "[bot]")
						break
					}
				}
				at = str(v, "created_at")
			}
			if actor != "" && at > s.seen[actor] {
				s.seen[actor] = at
			}
		}
	}
}
func (s *scan) actions(p, name, web string, repo bool) {
	base := p + "/actions"
	defaults := s.one(base + "/permissions/workflow")
	allowed := s.one(base + "/permissions")
	fork := s.one(base + "/permissions/fork-pr-contributor-approval")
	access := str(defaults, "default_workflow_permissions")
	i := Item{Kind: "Actions", Name: name, Scope: name, URL: web + "/actions", Permissions: map[string]string{"GITHUB_TOKEN": access, "Allowed actions": str(allowed, "allowed_actions"), "Fork approval": str(fork, "approval_policy")}}
	if access == "" {
		i.Status = "Unverified"
		i.Issues = []string{"Default token permissions unknown"}
	} else if allowed["enabled"] == false {
		i.Status = "Disabled"
	}
	s.add(i, name)
	for _, secret := range s.many(base+"/secrets", "secrets") {
		key := str(secret, "name")
		s.add(Item{Kind: "Secret", Name: key, Scope: name, Updated: str(secret, "updated_at"), URL: web + "/secrets/actions"}, name+"/"+key)
	}
	if !repo {
		return
	}
	for _, w := range s.many(base+"/workflows", "workflows") {
		path := str(w, "path")
		if !strings.HasPrefix(path, ".github/workflows/") {
			continue
		}
		data, e := base64.StdEncoding.DecodeString(str(s.one(p+"/contents/.github/workflows/"+url.PathEscape(strings.TrimPrefix(path, ".github/workflows/"))), "content"))
		if e != nil || len(data) == 0 {
			s.warn(path, fmt.Errorf("workflow unavailable"))
			continue
		}
		issues, e := Workflow(data, access == "write")
		if e != nil {
			s.warn(path, fmt.Errorf("invalid YAML"))
			continue
		}
		run := s.one(base + "/workflows/" + str(w, "id") + "/runs?per_page=1")
		var last string
		if rows, _ := run["workflow_runs"].([]any); len(rows) > 0 {
			v, _ := rows[0].(Obj)
			last = str(v, "created_at")
		}
		s.add(Item{Kind: "Workflow", Name: str(w, "name"), Scope: name, URL: str(w, "html_url"), Last: last, Issues: issues, Status: str(w, "state")}, name+"/"+str(w, "id"))
	}
}

var pinned = regexp.MustCompile("@[0-9a-fA-F]{40}$")

func writes(v any, inherited bool) bool {
	if v == nil {
		return inherited
	}
	if m, ok := v.(Obj); ok {
		for _, x := range m {
			if x == "write" {
				return true
			}
		}
	}
	return v == "write-all"
}
func Workflow(data []byte, defaultWrite bool) ([]string, error) {
	var doc struct {
		Permissions any
		Jobs        map[string]struct {
			Permissions any
			Uses        string
			Steps       []struct{ Uses string }
		}
	}
	if e := yaml.Unmarshal(data, &doc); e != nil {
		return nil, e
	}
	var out []string
	if writes(doc.Permissions, false) {
		out = append(out, "Workflow write permissions")
	}
	for name, j := range doc.Jobs {
		if writes(j.Permissions, false) {
			out = append(out, "Job write permissions · "+name)
		}
		check := func(ref string) {
			if ref == "" || strings.HasPrefix(ref, "./") || strings.HasPrefix(ref, "docker://") || pinned.MatchString(ref) {
				return
			}
			label := "Unpinned"
			if writes(j.Permissions, writes(doc.Permissions, defaultWrite)) {
				label = "Write + unpinned"
			}
			out = append(out, label+" · "+strings.Split(ref, "@")[0])
		}
		check(j.Uses)
		for _, step := range j.Steps {
			check(step.Uses)
		}
	}
	return out, nil
}
