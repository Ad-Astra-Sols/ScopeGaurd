package policy

import (
	"slices"
	"testing"
	"time"
)

func TestRules(t *testing.T) {
	now := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	past := "2025-01-01T00:00:00Z"
	for _, tc := range []struct {
		i          Item
		risk, flag string
	}{
		{Item{Permissions: map[string]string{"contents": "read"}}, "Low", ""},
		{Item{Permissions: map[string]string{"administration": "write"}}, "Critical", "Administrative access"},
		{Item{Scope: "all", Permissions: map[string]string{"contents": "write"}}, "Critical", "All repositories with write access"},
		{Item{Permissions: map[string]string{"contents": "write"}}, "Medium", "Write access"},
		{Item{Kind: "Deploy key", Permissions: map[string]string{"contents": "write"}}, "High", "Write enabled"},
		{Item{Permissions: map[string]string{"GITHUB_TOKEN": "write"}}, "High", "Write enabled"},
		{Item{Issues: []string{"Write + unpinned · ci"}}, "High", "Write + unpinned · ci"},
		{Item{Issues: []string{"Unpinned"}}, "Medium", "Unpinned"},
		{Item{Kind: "Token"}, "High", "No expiration"},
		{Item{Kind: "Request", Expires: past}, "Medium", "Expired"},
		{Item{Kind: "Token", Expires: "2026-04-09T00:00:00Z"}, "Medium", "Expires soon"},
		{Item{Kind: "Token", Last: past, Expires: "2026-04-15T00:00:00Z"}, "High", "Stale"},
		{Item{Kind: "GitHub App", First: past}, "Medium", "Stale"},
		{Item{Kind: "Secret", Updated: past}, "Medium", "Rotation overdue"},
		{Item{Source: "Manual"}, "Medium", "Review due"},
		{Item{Note: Note{Days: 10, Reviewed: "2026-03-31"}}, "Low", ""},
		{Item{Kind: "Token", Note: Note{Exemption: "accepted"}}, "Low", "Exempt"},
		{Item{Note: Note{Exemption: "accepted", Until: "2026-04-02"}}, "Medium", "Exemption expires soon"},
		{Item{Note: Note{Exemption: "accepted", Until: "2026-04-01"}}, "Medium", "Exemption expired"},
	} {
		got := Score(tc.i, now)
		if got.Risk != tc.risk || tc.flag != "" && !slices.Contains(got.Flags, tc.flag) {
			t.Errorf("%+v", got)
		}
	}
}
func TestDrift(t *testing.T) {
	a := Item{ID: "a", Permissions: map[string]string{"contents": "read"}}
	b := Item{ID: "a", Permissions: map[string]string{"contents": "write"}, Scope: "all", Repos: []string{"repo"}, Flags: []string{"Stale"}, Status: "Active"}
	if len(Diff(Item{}, a)) != 1 || len(Diff(a, b)) != 5 || len(Diff(b, b)) != 0 {
		t.Fatal("drift")
	}
}
