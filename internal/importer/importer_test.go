package importer

import (
	"os"
	"path/filepath"
	"testing"
)

// matchKnown: segment matching with -w/-v suffix strip, strict exact or
// `repo-` prefix, longest-repo-wins, alias applied at the segment level.
func TestMatchKnown(t *testing.T) {
	t.Parallel()
	known := map[string]string{
		"widgets":     "acme__widgets",
		"widgets-api": "acme__widgets-api",
		"app":         "acme__app",
	}
	cases := []struct {
		name, cwd string
		renames   map[string]string
		want      string
	}{
		{"exact segment", "/tmp/acme/widgets", nil, "acme__widgets"},
		{"worker suffix stripped", "/tmp/nightshift/widgets-w3", nil, "acme__widgets"},
		{"variant suffix stripped", "/tmp/drain/widgets-v2", nil, "acme__widgets"},
		{"longest repo wins", "/tmp/x/widgets-api", nil, "acme__widgets-api"},
		{"repo- prefix matches", "/tmp/x/widgets-feature-branch", nil, "acme__widgets"},
		{"short name never matches longer repo", "/tmp/x/widget", nil, ""},
		{"no match", "/tmp/other/thing", nil, ""},
		{"rename routes the segment", "/tmp/x/oldname",
			map[string]string{"oldname": "acme__app"}, "acme__app"},
		{"rename of bare (suffix-stripped) segment", "/tmp/x/oldname-w1",
			map[string]string{"oldname": "acme__app"}, "acme__app"},
	}
	for _, c := range cases {
		if got := matchKnown(c.cwd, known, c.renames); got != c.want {
			t.Errorf("%s: matchKnown(%q) = %q, want %q", c.name, c.cwd, got, c.want)
		}
	}
}

// route confidence levels: alias = high; path match = medium; unresolved =
// miscellaneous/low. (The live-remote high path needs a real git repo and is
// covered by scripts/test-import.sh.)
func TestRouteConfidence(t *testing.T) {
	t.Parallel()
	aliases := map[string]string{"widgets": "acme__widgets"}
	known := map[string]string{"gadgets": "acme__gadgets"}
	if k, c, r := route("/gone/widgets", aliases, known); k != "acme__widgets" || c != "high" || r != "" {
		t.Errorf("alias route = %q/%q/%q", k, c, r)
	}
	if k, c, r := route("/gone/gadgets-w2", nil, known); k != "acme__gadgets" || c != "medium" || r != "" {
		t.Errorf("path route = %q/%q/%q", k, c, r)
	}
	if k, c, r := route("/gone/unknown", nil, known); k != "miscellaneous" || c != "low" || r != "" {
		t.Errorf("unresolved route = %q/%q/%q", k, c, r)
	}
}

// liveSessions: only non-BACKFILLED logs gate; the banner check reads the
// file head, and the (session, day) view has one pair per live log file.
func TestLiveSessions(t *testing.T) {
	t.Parallel()
	data := t.TempDir()
	write := func(day, name, content string) {
		d := filepath.Join(data, "projects", "p__x", "log", day)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("2026-05-20", "wt.sess1.md", "# live\n\n## 10:00:00\n\nhi\n")
	write("2026-05-21", "wt.sess1.md", "# imported\n"+Banner+"\n## 10:00:00\n\nhi\n")
	live, liveDays := liveSessions(data)
	if !live["sess1"] {
		t.Error("sess1 has a live day and must be live")
	}
	if !liveDays[[2]string{"sess1", "2026-05-20"}] {
		t.Error("live day missing")
	}
	if liveDays[[2]string{"sess1", "2026-05-21"}] {
		t.Error("BACKFILLED day must not count as live")
	}
}

func TestTokenRowJSON(t *testing.T) {
	t.Parallel()
	r := tokenRow{ts: "2026-05-20T10:01:00Z", session: "s1", model: "claude-opus-4-8",
		in: 120, out: 340, cacheCreate: 0, cacheRead: 7000, auto: false,
		turn: "2026-05-20T10:00:00Z"}
	want := `{"ts": "2026-05-20T10:01:00Z", "session": "s1", "model": "claude-opus-4-8", ` +
		`"in": 120, "out": 340, "cache_create": 0, "cache_read": 7000, "auto": false, ` +
		`"turn": "2026-05-20T10:00:00Z"}`
	if got := r.json(); got != want {
		t.Errorf("sidecar row:\ngot  %s\nwant %s", got, want)
	}
}

// headless: only `claude -p` transcripts (entrypoint "sdk-cli") are skipped
// from the prompt log; interactive and SDK-app sessions stay, and the env
// override logs everything.
func TestHeadless(t *testing.T) {
	dir := t.TempDir()
	write := func(name, entry string) string {
		p := filepath.Join(dir, name)
		line := `{"type":"user","entrypoint":"` + entry + `","message":{"role":"user","content":"hi"}}` + "\n"
		if err := os.WriteFile(p, []byte(line), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cases := map[string]bool{"sdk-cli": true, "cli": false, "sdk-ts": false}
	for entry, want := range cases {
		if got := headless(write(entry+".jsonl", entry)); got != want {
			t.Errorf("headless(%s) = %v, want %v", entry, got, want)
		}
	}
	if headless(filepath.Join(dir, "missing.jsonl")) {
		t.Error("missing file should not count as headless")
	}
	t.Setenv("DEVBRAIN_CAPTURE_HEADLESS", "1")
	if headless(filepath.Join(dir, "sdk-cli.jsonl")) {
		t.Error("DEVBRAIN_CAPTURE_HEADLESS=1 should log headless runs")
	}
}
