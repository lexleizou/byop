package main

import (
	"os"
	"strings"
	"testing"
)

// TestClaudeSearchSecondSessionBodyMatch covers the increment-2 scan: two
// sessions where only the second one's visible assistant prose carries the
// needle, so a title-only filter would miss it.
func TestClaudeSearchSecondSessionBodyMatch(t *testing.T) {
	dir := t.TempDir()
	first := writeClaudeSearchFixture(t, dir, "session-a.jsonl", `{"type":"session","id":"a","cwd":"/w","timestamp":"2026-01-01T00:00:00Z"}
{"type":"message","message":{"role":"user","content":"hello about tortoises nowhere"}}
{"type":"message","message":{"role":"assistant","content":[{"type":"text","text":"the shell is green"}]}}
{"type":"message","message":{"role":"assistant","content":[{"type":"toolUse","name":"read","arguments":"{\"needle\":\"quicksilver mine\"}"}]}}
`)
	second := writeClaudeSearchFixture(t, dir, "session-b.jsonl", `{"type":"session","id":"b","cwd":"/w","timestamp":"2026-01-01T00:00:01Z"}
{"type":"message","message":{"role":"user","content":"what does the fox say"}}
{"type":"message","message":{"role":"assistant","content":[{"type":"text","text":"quicksilver mine shimmer"}]}}
`)
	sessions := []piSessionSummary{
		{Path: first, Title: "Untitled session"},
		{Path: second, Title: "Untitled session"},
	}
	hits := claudeScanSessionBodies(sessions, "quicksilver mine")
	if hits[first] {
		t.Fatal("the first session must not match: its needle only lives in a tool call")
	}
	if !hits[second] {
		t.Fatal("the second session must match: its assistant prose carries the needle")
	}
}

// TestClaudeSearchVisibleTextIgnoresToolAndThinking keeps the search on the
// prose the reader saw: tool arguments and thinking blocks never count.
func TestClaudeSearchVisibleTextIgnoresToolAndThinking(t *testing.T) {
	dir := t.TempDir()
	path := writeClaudeSearchFixture(t, dir, "session-tool.jsonl", `{"type":"session","id":"t","cwd":"/w","timestamp":"2026-01-01T00:00:00Z"}
{"type":"message","message":{"role":"assistant","content":[{"type":"thinking","thinking":"quicksilver mine plans"}]}}
{"type":"message","message":{"role":"user","content":[{"type":"toolResult","text":"quicksilver mine output"}]}}
`)
	if claudeSessionVisibleTextContains(path, "quicksilver mine") {
		t.Fatal("thinking and toolResult text must never match")
	}
}

// TestClaudeSearchQuerySwitchInvalidates covers the generation guard: a
// scan that lands after the query changed must drop its stale hits, and the
// state must never write into a nil map on the way.
func TestClaudeSearchQuerySwitchInvalidates(t *testing.T) {
	state := &appState{}
	state.sessionSearchQuery = "one"
	firstGeneration := state.claudeSessionSearchPrepare("one", nil)
	if firstGeneration == 0 {
		t.Fatal("the first query must bump the generation past the zero sentinel")
	}
	// The query switched; the stale scan lands with the old generation.
	if state.claudeSessionSearchPrepare("two", nil) != firstGeneration+1 {
		t.Fatal("a query change must bump the generation")
	}
	stale := map[string]bool{"/tmp/stale": true}
	state.claudeApplySearchHits(firstGeneration, "one", stale)
	if len(state.sessionSearchHits["one"]) != 0 {
		t.Fatal("a stale scan must never land its hits")
	}
	// The current generation lands, even into the nil-map state a fresh
	// appState starts in.
	current := map[string]bool{"/tmp/a": true}
	state.claudeApplySearchHits(state.sessionSearchGeneration, "one", current)
	if !state.claudeSessionSearchMatches(piSessionSummary{Path: "/tmp/a"}, "one") {
		t.Fatal("the current scan's hit must answer the matcher")
	}
	// An invalidated list drops the hits and lets the next frame rescan.
	state.claudeSessionSearchInvalidate()
	if state.sessionSearchHits != nil || state.sessionSearchScanning != nil {
		t.Fatal("the invalidation must drop the cached hits and scans")
	}
	if state.claudeSessionSearchMatches(piSessionSummary{Path: "/tmp/a"}, "one") {
		t.Fatal("an invalidated search must not answer from stale hits")
	}
}

// TestClaudeSearchNilMapSafety walks the matcher over a zero appState: no
// panics, and the optimistic answer is the scanning state.
func TestClaudeSearchNilMapSafety(t *testing.T) {
	state := &appState{}
	if state.claudeSessionSearchMatches(piSessionSummary{Path: "/tmp/x", Title: "untitled"}, "needle") {
		t.Fatal("before any scan the matcher must not claim an unproven hit")
	}
	state.claudeSessionSearchPrepare("needle", nil)
	if state.sessionSearchHits["needle"] == nil {
		t.Fatal("the sync must initialise the hit map, never write into nil")
	}
}

func writeClaudeSearchFixture(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := dir + string(os.PathSeparator) + name
	if err := os.WriteFile(path, []byte(strings.TrimSpace(content)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
