package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"byop/locales"

	"github.com/egoist/mygo/ui"
)

// p33IsolatedState returns an appState backed by a throwaway config dir so the
// Claude persistence setters never touch the developer's real preferences.json.
func p33IsolatedState(t *testing.T) *appState {
	t.Helper()
	t.Setenv("BYOP_CONFIG_DIR", t.TempDir())
	state := newAppState()
	state.preferences.AppearancePreset = string(appearancePresetClaude)
	return state
}

// p33RenderState returns a Claude appState backed by a throwaway config dir,
// fully initialised through newAppState so state.view renders the whole shell
// (navigation included) without touching the developer's real preferences.
func p33RenderState(t *testing.T) *appState {
	t.Helper()
	currentAppearanceDark = func() bool { return false }
	currentAppearanceHighContrast = func() bool { return false }
	currentAppearanceReduceMotion = func() bool { return false }
	state := p33IsolatedState(t)
	state.page = pageChat
	state.piConn = piConnected
	state.run = runCompleted
	state.claudeHomeStyle = "classic"
	return state
}

func TestP33ExtendedClaudeViewToggle(t *testing.T) {
	state := p33IsolatedState(t)
	if !state.claudePresetActive() {
		t.Fatal("claudePresetActive should be true")
	}
	prev := state.claudeTrajectory
	state.setClaudeTrajectory(!prev)
	if state.claudeTrajectory != !prev {
		t.Fatalf("toggle failed: was %v, now %v", prev, state.claudeTrajectory)
	}
	// It must persist to the throwaway store.
	reloaded, _ := state.preferencesStore.load()
	if (reloaded.ClaudeChatView == "trajectory") != !prev {
		t.Fatalf("trajectory choice not persisted: %q", reloaded.ClaudeChatView)
	}
	state.setClaudeTrajectory(prev)
}

func TestP33ExtendedClaudeProcessFlat(t *testing.T) {
	state := p33IsolatedState(t)
	prev := state.claudeProcessFlat
	state.setClaudeProcessFlat(!prev)
	if state.claudeProcessFlat != !prev {
		t.Fatalf("toggle failed: was %v, now %v", prev, state.claudeProcessFlat)
	}
	reloaded, _ := state.preferencesStore.load()
	if reloaded.ClaudeProcessFlat != !prev {
		t.Fatalf("flat choice not persisted: %v", reloaded.ClaudeProcessFlat)
	}
	state.setClaudeProcessFlat(prev)
}

// TestP33ExtendedClaudeProcessFlatChangesRenderer asserts the Flat/Column
// preference drives the *actual* process renderer through the real P29
// activity data, and that clicking an activity opens its detail on BOTH
// paths (finding #14/#9: not a placeholder — same fold, same detail).
func TestP33ExtendedClaudeProcessFlatChangesRenderer(t *testing.T) {
	build := func() *appState {
		state := p33RenderState(t)
		state.chat = []chatMessage{
			{role: chatUser, status: "Complete",
				blocks: []chatBlock{p29TextBlock("Show me the steps", "")}},
			{role: chatAssistant, status: "Complete", blocks: []chatBlock{
				p29ThinkBlock("ponder this", ""),
				{kind: chatBlockTool, tool: toolCallView{
					id: "call-9", name: "read", status: toolCallCompleted,
					arguments: `{"path":"internal/pi.go"}`, result: "package main\n",
				}},
				p29TextBlock("Done reading it.", ""),
			}},
		}
		return state
	}
	summary := p29ProcessTitleParts(1, 1, false, "0s")
	head := text("p29ReadDone") + " " + textArgs("p29ProcessSteps", map[string]any{"count": 2})

	for _, flat := range []bool{false, true} {
		state := build()
		state.claudeProcessFlat = flat
		tt := ui.NewTester(state.view, 1180, 760)
		if _, ok := tt.Find(summary); !ok {
			t.Fatalf("flat=%v: fold control missing: %#v", flat, tt.Texts())
		}
		if err := tt.Click(summary); err != nil {
			t.Fatalf("flat=%v: click summary: %v", flat, err)
		}
		tt.Advance(600 * time.Millisecond)
		if _, ok := tt.Find(head); !ok {
			t.Fatalf("flat=%v: activity row missing after opening process: %#v", flat, tt.Texts())
		}
		if err := tt.Click(head); err != nil {
			t.Fatalf("flat=%v: click activity head %q: %v; texts=%#v", flat, head, err, tt.Texts())
		}
		tt.Advance(300 * time.Millisecond)
		if _, ok := tt.Find("ponder this"); !ok {
			t.Fatalf("flat=%v: thinking detail did not open: %#v", flat, tt.Texts())
		}
		if _, ok := tt.Find("internal/pi.go"); !ok {
			t.Fatalf("flat=%v: tool detail did not open: %#v", flat, tt.Texts())
		}
	}
}

func TestP33ExtendedClaudeHomeStyle(t *testing.T) {
	state := p33IsolatedState(t)
	state.setClaudeHomeStyle("studio")
	if state.claudeHomeStyleResolved() != "studio" {
		t.Fatal("setClaudeHomeStyle(studio) failed")
	}
	reloaded, _ := state.preferencesStore.load()
	if reloaded.ClaudeHomeStyle != "studio" {
		t.Fatalf("home style not persisted: %q", reloaded.ClaudeHomeStyle)
	}
	state.setClaudeHomeStyle("invalid")
	if state.claudeHomeStyleResolved() != "classic" {
		t.Fatal("invalid style should fallback to classic")
	}
}

func TestP33ExtendedClaudeMascotVisibility(t *testing.T) {
	state := p33IsolatedState(t)
	if state.claudeMascotHidden {
		t.Fatal("mascot visible by default")
	}
	state.setClaudeMascotHidden(true)
	if !state.claudeMascotHidden {
		t.Fatal("hide-mascot toggle failed")
	}
	reloaded, _ := state.preferencesStore.load()
	if !reloaded.ClaudeMascotHidden {
		t.Fatal("mascot visibility not persisted")
	}
	// Observable: a rendered Claude view must drop the mascot when hidden.
	state.piConn = piConnected
	state.hud.stats = &piSessionStats{Tokens: piSessionTokens{Input: 100, Output: 50}}
	tt := ui.NewTester(state.view, 1180, 760)
	tt.Frame()
	if _, ok := tt.Find(text("claudeMascotLabel")); ok {
		t.Fatal("mascot still rendered while hidden")
	}
	state.setClaudeMascotHidden(false)
	tt.Frame()
	if _, ok := tt.Find(text("claudeMascotLabel")); !ok {
		t.Fatal("mascot missing after re-enabling")
	}
}

func TestP33ExtendedClaudeStatsItemsLocalized(t *testing.T) {
	state := p33IsolatedState(t)
	if items := state.claudeStatsItems(); len(items) != 0 {
		t.Fatalf("empty state should yield 0 items, got %d: %v", len(items), items)
	}
	state.hud.stats = &piSessionStats{
		Tokens: piSessionTokens{Input: 1200, Output: 500, CacheRead: 1000, CacheWrite: 200},
		Cost:   0.0042,
	}
	state.chat = []chatMessage{
		{role: chatUser},
		{role: chatAssistant, blocks: []chatBlock{
			{kind: chatBlockText, text: "answer"},
			{kind: chatBlockTool, tool: toolCallView{id: "1", name: "read", status: toolCallCompleted}},
			{kind: chatBlockTool, tool: toolCallView{id: "2", name: "edit", status: toolCallCompleted}},
		}},
	}
	label := state.claudeStatsLabel()
	// Every stat must resolve through the catalog: never a raw key leak.
	if strings.Contains(label, "claudeStat") {
		t.Fatalf("stats row leaked an unresolved key: %q", label)
	}
	wantInput := textArgs("claudeStatInput", map[string]any{"tokens": formatPiTokens(1200)})
	wantSteps := textArgs("claudeStatSteps", map[string]any{"count": 2})
	wantTurns := textArgs("claudeStatTurns", map[string]any{"count": 1})
	for _, want := range []string{wantInput, wantSteps, wantTurns, "$0.004"} {
		if !strings.Contains(label, want) {
			t.Errorf("stats row missing %q: %q", want, label)
		}
	}
}

// TestP33ExtendedStatsLocalizedBothLocales proves the stats keys resolve in
// both shipped languages and are not English-only.
func TestP33ExtendedStatsLocalizedBothLocales(t *testing.T) {
	args := map[string]any{
		"tokens": "1.2k", "read": "1k", "write": "200",
		"rate": "24.0", "context": "12k/200k", "duration": "5s", "count": 3,
	}
	for _, key := range []string{
		"claudeStatElapsed", "claudeStatInput", "claudeStatOutput",
		"claudeStatCache", "claudeStatSpeed", "claudeStatContext",
		"claudeStatTurns", "claudeStatSteps",
	} {
		en := locales.Catalog.Format("en", key, args)
		zh := locales.Catalog.Format("zh-Hans", key, args)
		if en == key || zh == key {
			t.Errorf("key %s unresolved: en=%q zh=%q", key, en, zh)
		}
	}
	if locales.Catalog.Format("en", "claudeStatInput", args) == locales.Catalog.Format("zh-Hans", "claudeStatInput", args) {
		t.Error("claudeStatInput identical across locales; translation missing")
	}
}

func TestP33ExtendedClaudeTurnStepsMeaningful(t *testing.T) {
	turns := countClaudeTurns([]chatMessage{
		{role: chatUser}, {role: chatAssistant}, {role: chatUser}, {role: chatAssistant},
	})
	if turns != 2 {
		t.Fatalf("turns = %d, want 2", turns)
	}
	// Steps are tool calls only: prose text blocks must not be counted.
	steps := countClaudeSteps([]chatMessage{
		{role: chatUser},
		{role: chatAssistant, blocks: []chatBlock{
			{kind: chatBlockText},
			{kind: chatBlockTool},
			{kind: chatBlockText},
			{kind: chatBlockTool},
		}},
	})
	if steps != 2 {
		t.Fatalf("steps = %d, want 2 (tool calls only)", steps)
	}
}

func TestP33ExtendedClaudeElapsedLabel(t *testing.T) {
	state := p33IsolatedState(t)
	if el := state.claudeElapsedLabel(); el != "" {
		t.Fatalf("no stats should yield empty, got %q", el)
	}
	now := time.Now()
	state.hud.stats = &piSessionStats{}
	state.chat = []chatMessage{
		{role: chatUser},
		{role: chatAssistant, startedAt: now.Add(-5 * time.Second), endedAt: now},
	}
	if el := state.claudeElapsedLabel(); el == "" {
		t.Fatal("should produce elapsed label")
	}
}

func TestP33ExtendedStatsRowVisible(t *testing.T) {
	state := p33RenderState(t)
	state.hud.stats = &piSessionStats{
		Tokens: piSessionTokens{Input: 2000, Output: 1000},
		Cost:   0.01,
	}
	state.chat = []chatMessage{
		{role: chatUser},
		{role: chatAssistant, blocks: []chatBlock{{kind: chatBlockText, text: "hi"}}},
	}
	want := textArgs("claudeStatInput", map[string]any{"tokens": formatPiTokens(2000)})
	tt := ui.NewTester(state.view, 1180, 760)
	tt.Frame()
	found := false
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, want) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("claude-stats-row missing %q: %#v", want, tt.Texts())
	}
}

func TestP33ExtendedStudioHomeWorkspaceActivity(t *testing.T) {
	state := p33RenderState(t)
	state.claudeHomeStyle = "studio"
	// Even on an empty new session (no HUD stats), the Studio home must show
	// the real current-workspace conversation count and active days.
	now := time.Now()
	state.piSessions = []piSessionSummary{
		{Path: "ws/a.jsonl", ID: "a", Title: "One", Created: now.Add(-48 * time.Hour), Updated: now.Add(-48 * time.Hour)},
		{Path: "ws/b.jsonl", ID: "b", Title: "Two", Created: now.Add(-2 * time.Hour), Updated: now.Add(-1 * time.Hour)},
	}
	sessions, days := state.claudeWorkspaceActivity()
	if sessions != 2 {
		t.Fatalf("sessions = %d, want 2", sessions)
	}
	if days != 2 {
		t.Fatalf("active days = %d, want 2 (two distinct dates)", days)
	}
	tt := ui.NewTester(state.view, 1180, 760)
	tt.Frame()
	wantCount := textArgs("claudeCountConversations", map[string]any{"count": 2})
	if _, ok := tt.Find(wantCount); !ok {
		t.Fatalf("Studio home missing workspace count %q: %#v", wantCount, tt.Texts())
	}
}

func TestP33ExtendedTrajectoryView(t *testing.T) {
	state := p33RenderState(t)
	state.claudeTrajectory = true
	// Include a non-user/assistant record between turns to prove the shared
	// p29 grouping cannot hang the trajectory loop (finding: infinite loop).
	state.chat = []chatMessage{
		{role: chatUser},
		{role: chatAssistant, blocks: []chatBlock{
			{kind: chatBlockTool, tool: toolCallView{name: "bash", status: toolCallCompleted}},
			{kind: chatBlockText, text: "Done — a long answer that must be cut on a rune edge 你好世界 🚀"},
		}},
		{role: chatRole("system")},
		{role: chatUser},
		{role: chatAssistant, blocks: []chatBlock{{kind: chatBlockText, text: "ok"}}},
	}
	// A frame must complete without panicking or hanging.
	tt := ui.NewTester(state.view, 1180, 760)
	tt.Frame()
}

func TestP33ExtendedTrajectoryUTF8Safe(t *testing.T) {
	// Cut on a rune boundary: slicing a multi-byte string must stay valid.
	cut := claudeEllipsis("你好世界测试文本需要截断", 3)
	if cut != "你好世…" {
		t.Fatalf("rune-safe cut wrong: %q", cut)
	}
	if !utf8Valid(cut) {
		t.Fatalf("truncated string is not valid UTF-8: %q", cut)
	}
	// Emoji is a single rune; cutting to 1 keeps it intact and adds the ellipsis.
	if got := claudeEllipsis("🚀boom", 1); got != "🚀…" {
		t.Fatalf("emoji cut wrong: %q", got)
	}
	if utf8Valid(claudeEllipsis("你好世界", 5)) {
		// no truncation when max >= length
		if claudeEllipsis("你好世界", 5) != "你好世界" {
			t.Fatal("short string altered")
		}
	}
}

func utf8Valid(s string) bool {
	for _, r := range s {
		if r == 0xFFFD {
			return false
		}
	}
	return true
}

func TestP33ExtendedStatsPopoverOpens(t *testing.T) {
	state := p33RenderState(t)
	state.hud.stats = &piSessionStats{
		Tokens: piSessionTokens{Input: 1000, Output: 500, CacheRead: 800, CacheWrite: 100},
		Cost:   0.005,
	}
	state.chat = []chatMessage{
		{role: chatUser},
		{role: chatAssistant, blocks: []chatBlock{{kind: chatBlockText, text: "answer"}}},
	}
	tt := ui.NewTester(state.view, 1180, 760)
	tt.Frame()
	state.claudeStatsPopoverOpen = true
	tt.Frame()
	if _, ok := tt.Find(text("claudeStatsDetailTitle")); !ok {
		t.Fatalf("claude-stats-popover not found after opening: %#v", tt.Texts())
	}
}

func TestP33ExtendedCompactIsExplicitAndGuarded(t *testing.T) {
	state := p33IsolatedState(t)
	state.piConn = piConnected
	state.pi = &piClient{}
	// Compaction is not offered for a session with no turns.
	state.chat = nil
	if state.compactActionAvailable() {
		t.Fatal("compact offered on an empty session")
	}
	state.chat = []chatMessage{{role: chatUser}, {role: chatAssistant}}
	// autoCompact is no longer the availability criterion (finding #6).
	state.hud.autoCompact = false
	if !state.compactActionAvailable() {
		t.Fatal("compact should be available on an idle connected session with turns")
	}
	state.run = runStreaming
	if state.compactActionAvailable() {
		t.Fatal("compact offered while a run is active")
	}
}

// p33PopoverState returns a connected Claude chat state with real stats so the
// stats row (and thus its popover anchor) renders, backed by a throwaway config.
func p33PopoverState(t *testing.T) *appState {
	t.Helper()
	state := p33RenderState(t)
	state.hud.stats = &piSessionStats{
		Tokens: piSessionTokens{Input: 1000, Output: 500},
		Cost:   0.005,
	}
	state.chat = []chatMessage{
		{role: chatUser},
		{role: chatAssistant, blocks: []chatBlock{{kind: chatBlockText, text: "answer"}}},
	}
	return state
}

// TestP33ExtendedStatsPopoverDismissesThroughView verifies the stats popover,
// once open in the real view, can be dismissed by the explicit close button and
// by Escape (review-e #3: the PassThrough backdrop never fired, so it was stuck).
func TestP33ExtendedStatsPopoverDismissesThroughView(t *testing.T) {
	detail := text("claudeStatsDetailTitle")
	closeLabel := text("workspaceChangesClose")

	// Open by clicking the stats row through the view (a normal user gesture).
	state := p33PopoverState(t)
	tt := ui.NewTester(state.view, 1180, 760)
	tt.Frame()
	if state.claudeStatsPopoverOpen {
		t.Fatal("popover open before any interaction")
	}
	if err := tt.Click(state.claudeStatsLabel()); err != nil {
		t.Fatalf("stats row not clickable to open: %v; texts=%#v", err, tt.Texts())
	}
	tt.Frame()
	if !state.claudeStatsPopoverOpen {
		t.Fatalf("clicking the stats row did not open the popover: %#v", tt.Texts())
	}
	if _, ok := tt.Find(detail); !ok {
		t.Fatalf("stats detail not rendered while open: %#v", tt.Texts())
	}
	// The explicit, labelled close control is present.
	if _, ok := tt.Find(closeLabel); !ok {
		t.Fatalf("explicit close button missing: %#v", tt.Texts())
	}
	// Close via the button.
	if err := tt.Click(closeLabel); err != nil {
		t.Fatalf("close button not clickable: %v", err)
	}
	tt.Frame()
	if state.claudeStatsPopoverOpen {
		t.Fatal("popover still open after clicking the close button")
	}
	if _, ok := tt.Find(detail); ok {
		t.Fatal("popover still rendered after close")
	}

	// Escape dismisses it too (the other restored dismissal path).
	state2 := p33PopoverState(t)
	state2.claudeStatsPopoverOpen = true
	tt2 := ui.NewTester(state2.view, 1180, 760)
	tt2.Frame()
	if _, ok := tt2.Find(detail); !ok {
		t.Fatal("stats detail missing after opening for Escape test")
	}
	tt2.Key(0, ui.KeyEscape)
	tt2.Frame()
	if state2.claudeStatsPopoverOpen {
		t.Fatal("Escape did not dismiss the stats popover")
	}
}

// TestP33ExtendedSettingsPopoverDismissesThroughView verifies the Claude
// settings popover opens by clicking its header button, keeps its toggles
// usable (the press stays inside the panel, so it does not dismiss and the
// value changes), and closes via Escape.
func TestP33ExtendedSettingsPopoverDismissesThroughView(t *testing.T) {
	state := p33PopoverState(t)
	state.claudeProcessFlat = true // so clicking "Column" is an observable change
	tt := ui.NewTester(state.view, 1180, 760)
	tt.Frame()
	if err := tt.Click(text("claudeSettingsLabel")); err != nil {
		t.Fatalf("settings button not clickable: %v; texts=%#v", err, tt.Texts())
	}
	tt.Frame()
	if !state.claudeSettingsOpen {
		t.Fatalf("settings button did not open the popover: %#v", tt.Texts())
	}
	if _, ok := tt.Find(text("workspaceChangesClose")); !ok {
		t.Fatalf("settings popover missing close control: %#v", tt.Texts())
	}
	// A toggle inside the panel changes the value AND keeps the popover open.
	if err := tt.Click(text("claudeProcessColumn")); err != nil {
		t.Fatalf("process toggle missing: %v", err)
	}
	tt.Frame()
	if state.claudeProcessFlat {
		t.Fatal("Column toggle did not take effect (toggles must be preserved)")
	}
	if !state.claudeSettingsOpen {
		t.Fatal("settings popover dismissed by an in-panel toggle")
	}
	// Escape closes it.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if state.claudeSettingsOpen {
		t.Fatal("Escape did not dismiss the settings popover")
	}
}

// TestP33ExtendedTrajectoryTurnNumbering proves turn numbers come from a turn
// counter, not the message index (a turn with extra records used to skip
// numbers, e.g. showing #3 after #1).
func TestP33ExtendedTrajectoryTurnNumbering(t *testing.T) {
	state := p33RenderState(t)
	state.claudeTrajectory = true
	state.chat = []chatMessage{
		{role: chatUser},
		{role: chatAssistant, blocks: []chatBlock{{kind: chatBlockText, text: "one"}}},
		{role: chatAssistant, blocks: []chatBlock{{kind: chatBlockText, text: "extra"}}},
		{role: chatAssistant, blocks: []chatBlock{{kind: chatBlockText, text: "more"}}},
		{role: chatUser},
		{role: chatAssistant, blocks: []chatBlock{{kind: chatBlockText, text: "two"}}},
	}
	tt := ui.NewTester(state.view, 1180, 760)
	tt.Frame()
	if _, ok := tt.Find("#1"); !ok {
		t.Fatalf("turn #1 missing: %#v", tt.Texts())
	}
	if _, ok := tt.Find("#2"); !ok {
		t.Fatalf("turn #2 missing (numbering skipped): %#v", tt.Texts())
	}
	if _, ok := tt.Find("#3"); ok {
		t.Fatalf("turn numbering still derived from the index (#3 shown): %#v", tt.Texts())
	}
}

// writeP33Session writes a minimal Pi session JSONL whose user/assistant
// messages fall on the given offsets from now, with real usage on the assistant
// records, and returns its path for the workspace-usage scan to read.
func writeP33Session(t *testing.T, dir, id string, dayOffsets []int, now time.Time) string {
	t.Helper()
	var b strings.Builder
	header := now.UTC().Format(time.RFC3339Nano)
	b.WriteString(`{"type":"session","version":3,"id":"` + id + `","timestamp":"` + header + `","cwd":"/ws"}` + "\n")
	for _, off := range dayOffsets {
		ts := now.AddDate(0, 0, -off).UTC().Format(time.RFC3339Nano)
		b.WriteString(`{"type":"message","id":"u-` + id + `","timestamp":"` + ts +
			`","message":{"role":"user","content":"hi"}}` + "\n")
		b.WriteString(`{"type":"message","id":"a-` + id + `","timestamp":"` + ts +
			`","message":{"role":"assistant","content":"ok","usage":{"input":100,"output":20,"cacheRead":5,"cacheWrite":1,"cost":{"total":0.0042}}}}` + "\n")
	}
	path := filepath.Join(dir, id+".jsonl")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestP33ExtendedWorkspaceUsageSnapshot proves the Studio seven-day overview is
// built from the real JSONL user/assistant records — rounds, tokens and Pi's
// recorded cost — and only counts days inside the seven-day window.
func TestP33ExtendedWorkspaceUsageSnapshot(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	paths := []piSessionSummary{
		{Path: writeP33Session(t, dir, "a", []int{0, 2}, now), ID: "a", Updated: now},
		// This session is older than the window, so it must contribute nothing.
		{Path: writeP33Session(t, dir, "b", []int{9}, now), ID: "b", Updated: now.AddDate(0, 0, -9)},
	}
	usage := buildClaudeWorkspaceUsage(paths, now)
	if usage.Rounds != 2 {
		t.Fatalf("rounds = %d, want 2 (today and two days ago, in-window only)", usage.Rounds)
	}
	if usage.ActiveDays != 2 {
		t.Fatalf("active days = %d, want 2", usage.ActiveDays)
	}
	if usage.Input != 200 || usage.Output != 40 {
		t.Fatalf("tokens wrong: in=%d out=%d (want 200/40)", usage.Input, usage.Output)
	}
	if !usage.CostKnown {
		t.Fatal("cost should be known from Pi's recorded usage")
	}
	if usage.Cost < 0.0083 || usage.Cost > 0.0085 {
		t.Fatalf("cost = %v, want ~0.0084", usage.Cost)
	}
	// Rendering the Studio home must show the real seven-day totals with no
	// per-frame I/O — the snapshot is already on the state.
	state := p33RenderState(t)
	state.claudeHomeStyle = "studio"
	state.claudeWorkspaceUsage = usage
	tt := ui.NewTester(state.view, 1180, 760)
	tt.Frame()
	if _, ok := tt.Find(text("claudeWorkspaceSevenDayTitle")); !ok {
		t.Fatalf("seven-day card title missing: %#v", tt.Texts())
	}
	wantRounds := textArgs("claudeCountRounds", map[string]any{"count": 2})
	if _, ok := tt.Find(wantRounds); !ok {
		t.Fatalf("seven-day rounds total missing %q: %#v", wantRounds, tt.Texts())
	}
}

// writeP33UsageSession writes a one-day Pi session whose assistant messages use
// the given raw usage JSON payloads ("" means usage without a cost field), so a
// single scan can exercise the known / explicit-zero / unknown cost cases.
func writeP33UsageSession(t *testing.T, dir, id string, now time.Time, usageJSON ...string) string {
	t.Helper()
	var b strings.Builder
	b.WriteString(`{"type":"session","version":3,"id":"` + id + `","timestamp":"` +
		now.UTC().Format(time.RFC3339Nano) + `","cwd":"/ws"}` + "\n")
	ts := now.UTC().Format(time.RFC3339Nano)
	b.WriteString(`{"type":"message","id":"u","timestamp":"` + ts +
		`","message":{"role":"user","content":"hi"}}` + "\n")
	for i, usage := range usageJSON {
		b.WriteString(`{"type":"message","id":"a` + strconv.Itoa(i) + `","timestamp":"` + ts +
			`","message":{"role":"assistant","content":"ok",` + usage + `}}` + "\n")
	}
	path := filepath.Join(dir, id+".jsonl")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestP33ExtendedWorkspaceUsageCostUnknown proves the nullable cost handling:
// a message whose usage records no cost is unknown (not a guessed $0), an
// explicit cost.total of 0 is a known zero, and a mix of the two reports unknown
// rather than silently understating the total as only the priced messages.
func TestP33ExtendedWorkspaceUsageCostUnknown(t *testing.T) {
	// Usage present but no cost field at all -> unknown.
	noCost := buildClaudeWorkspaceUsage([]piSessionSummary{{
		Path: writeP33UsageSession(t, t.TempDir(), "a", time.Now(),
			`"usage":{"input":10,"output":5}`), Updated: time.Now(),
	}}, time.Now())
	if noCost.CostKnown {
		t.Fatal("usage with no recorded cost must stay unknown")
	}

	// An explicit cost.total of 0 -> a known zero, not "unknown".
	zero := buildClaudeWorkspaceUsage([]piSessionSummary{{
		Path: writeP33UsageSession(t, t.TempDir(), "b", time.Now(),
			`"usage":{"input":10,"output":5,"cost":{"total":0}}`), Updated: time.Now(),
	}}, time.Now())
	if !zero.CostKnown || zero.Cost != 0 {
		t.Fatalf("explicit cost.total 0 must be a known zero, got known=%v cost=%v", zero.CostKnown, zero.Cost)
	}

	// A mix of a priced message and an unpriced one -> unknown, not the partial.
	mixed := buildClaudeWorkspaceUsage([]piSessionSummary{{
		Path: writeP33UsageSession(t, t.TempDir(), "c", time.Now(),
			`"usage":{"input":10,"output":5,"cost":{"total":0.5}}`,
			`"usage":{"input":1,"output":1}`), Updated: time.Now(),
	}}, time.Now())
	if mixed.CostKnown {
		t.Fatalf("mixed known/unknown cost must report unknown, not the understated %v", mixed.Cost)
	}
}

// TestP33ExtendedClaudeModelSort asserts the picker order modes reorder whole
// families while preserving grouped context-capacity variants.
func TestP33ExtendedClaudeModelSort(t *testing.T) {
	families := []piModelFamily{
		{Provider: "vendorb", Key: "B Model", Label: "B Model",
			Variants: []piModel{{ID: "z-model", Name: "B Model", Provider: "vendorb", ContextWindow: 128000},
				{ID: "z-model@1m", Name: "B Model", Provider: "vendorb", ContextWindow: 1000000}}},
		{Provider: "vendora", Key: "claude-thing", Label: "Claude Thing",
			Variants: []piModel{{ID: "claude-3-5", Name: "Claude Thing", Provider: "vendora"}}},
		{Provider: "vendorc", Key: "A Model", Label: "A Model",
			Variants: []piModel{{ID: "a-model", Name: "A Model", Provider: "vendorc"}}},
	}
	// Catalog preserves the incoming order exactly.
	if got := claudeModelSortSortedFamilies(families, claudeModelSortCatalog); got[0].Key != "B Model" {
		t.Fatalf("catalog must not reorder: %#v", got)
	}
	// Model ID order sorts by the lowest variant model ID.
	byModel := claudeModelSortSortedFamilies(families, claudeModelSortModel)
	if byModel[0].Key != "A Model" || byModel[1].Key != "claude-thing" || byModel[2].Key != "B Model" {
		t.Fatalf("model order wrong: %#v", byModel)
	}
	// Brand order clusters the Claude brand first, then the rest by model.
	byBrand := claudeModelSortSortedFamilies(families, claudeModelSortBrand)
	if byBrand[0].Key != "claude-thing" {
		t.Fatalf("brand order should lead with the Claude family: %#v", byBrand)
	}
	// A family's capacity variants must stay together under every mode.
	for _, mode := range []string{claudeModelSortCatalog, claudeModelSortModel, claudeModelSortBrand} {
		for _, fam := range claudeModelSortSortedFamilies(families, mode) {
			if fam.Key == "B Model" && len(fam.Variants) != 2 {
				t.Fatalf("%s split a capacity family into %d variants", mode, len(fam.Variants))
			}
		}
	}
}
