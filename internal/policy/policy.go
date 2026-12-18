package policy

import (
	"slices"
	"strings"
	"time"
)

type Note struct {
	Owner, Reason, Exemption, Until, Reviewed string
	Days                                      int
}
type Item struct {
	ID, Account, Kind, Name, Scope, URL, First, Last, Source, Expires, Status, Updated string
	Permissions                                                                        map[string]string
	Repos, Issues                                                                      []string
	Note                                                                               Note
	Risk                                                                               string
	Score                                                                              int
	Flags                                                                              []string
}

const day = 24 * time.Hour

func Score(i Item, now time.Time) Item {
	i.Flags = nil
	i.Score = 10
	flag := func(n int, s string) { i.Score = max(i.Score, n); i.Flags = append(i.Flags, s) }
	for k, v := range i.Permissions {
		if v == "admin" || strings.HasSuffix(k, "administration") && v == "write" {
			flag(100, "Administrative access")
		} else if v == "write" {
			switch {
			case i.Kind == "Deploy key" || k == "GITHUB_TOKEN":
				flag(85, "Write enabled")
			case i.Scope == "all" && slices.Contains([]string{"contents", "actions", "workflows"}, k):
				flag(95, "All repositories with write access")
			default:
				flag(50, "Write access")
			}
		}
	}
	for _, s := range i.Issues {
		if strings.HasPrefix(s, "Write + unpinned") {
			flag(85, s)
		} else {
			flag(50, s)
		}
	}
	if i.Kind == "Token" || i.Kind == "Request" {
		if i.Expires == "" {
			flag(80, "No expiration")
		} else if t, _ := time.Parse(time.RFC3339, i.Expires); !t.After(now) || i.Status == "Expired" {
			flag(50, "Expired")
		} else if t.Before(now.Add(14 * day)) {
			flag(50, "Expires soon")
		}
	}
	last, _ := time.Parse(time.RFC3339, first(i.Last, i.First))
	if !last.IsZero() && now.Sub(last) > 90*day {
		switch i.Kind {
		case "Token":
			flag(80, "Stale")
		case "GitHub App", "Deploy key":
			flag(50, "Stale")
		}
	}
	if t, _ := time.Parse(time.RFC3339, i.Updated); i.Kind == "Secret" && now.Sub(t) > 180*day {
		flag(50, "Rotation overdue")
	}
	n := i.Note
	if n.Days > 0 || i.Source == "Manual" {
		days := n.Days
		if days == 0 {
			days = 90
		}
		if t, _ := time.Parse("2006-01-02", n.Reviewed); now.Sub(t) >= time.Duration(days)*day {
			flag(50, "Review due")
		}
	}
	if n.Exemption != "" {
		t, _ := time.Parse("2006-01-02", n.Until)
		if n.Until == "" || t.After(now) {
			i.Flags = []string{"Exempt"}
			i.Score = 5
			if n.Until != "" && t.Before(now.Add(14*day)) {
				flag(40, "Exemption expires soon")
			}
		} else {
			flag(50, "Exemption expired")
		}
	}
	slices.Sort(i.Flags)
	i.Flags = slices.Compact(i.Flags)
	switch {
	case i.Score >= 95:
		i.Risk = "Critical"
	case i.Score >= 80:
		i.Risk = "High"
	case i.Score >= 40:
		i.Risk = "Medium"
	default:
		i.Risk = "Low"
	}
	return i
}
func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
func Diff(a, b Item) []string {
	if a.ID == "" {
		return []string{"Added"}
	}
	var out []string
	rank := map[string]int{"read": 1, "write": 2, "admin": 3}
	for k, v := range b.Permissions {
		if rank[v] > rank[a.Permissions[k]] {
			out = append(out, k+" → "+v)
		}
	}
	if a.Scope != "all" && b.Scope == "all" {
		out = append(out, "All repositories")
	}
	for _, r := range b.Repos {
		if !slices.Contains(a.Repos, r) {
			out = append(out, "Repository added · "+r)
		}
	}
	for _, f := range b.Flags {
		if !slices.Contains(a.Flags, f) {
			out = append(out, f)
		}
	}
	if a.Status != b.Status {
		out = append(out, "Status changed · "+b.Status)
	}
	return out
}
