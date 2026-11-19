package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestClaudeBuiltinPalettes covers the six built-ins: unique ids, valid hex
// colours, and the classic one first as the fallback.
func TestClaudeBuiltinPalettes(t *testing.T) {
	if len(claudeBuiltinPalettes) != 6 {
		t.Fatalf("built-in palettes = %d, want 6", len(claudeBuiltinPalettes))
	}
	seen := map[string]bool{}
	for _, def := range claudeBuiltinPalettes {
		if def.ID == "" || seen[def.ID] {
			t.Fatalf("palette id %q is empty or duplicated", def.ID)
		}
		seen[def.ID] = true
		for _, value := range []string{def.Accent, def.Light.Canvas, def.Light.Text, def.Light.Link, def.Dark.Canvas, def.Dark.Text, def.Dark.Link} {
			if _, err := parseHexColor(value); err != nil {
				t.Fatalf("palette %s colour %q is not a hex colour", def.ID, value)
			}
		}
	}
	if claudeBuiltinPalettes[0].ID != "claude" || claudeBuiltinPalettes[0].Accent != "#d97757" {
		t.Fatal("the classic palette must stay first with the terracotta accent")
	}
}

// TestClaudePaletteCopyKeepsSchemes pins the P33 fix: beginning a draft from
// a built-in keeps the source's light and dark text, link and surface
// independently, and saving writes each scheme separately — Classic copied
// into a custom palette must never paint dark-mode text on a dark canvas.
func TestClaudePaletteCopyKeepsSchemes(t *testing.T) {
	classic := claudeBuiltinPalettes[0]
	s := &appState{preferences: defaultByopPreferences()}
	s.claudeBeginPaletteDraft(&classic)
	draft := s.claudePaletteDraft
	if draft == nil {
		t.Fatal("copying a built-in must open a draft")
	}
	if draft.lightText != strings.TrimSpace(classic.Light.Text) ||
		draft.darkText != strings.TrimSpace(classic.Dark.Text) ||
		draft.lightLink != strings.TrimSpace(classic.Light.Link) ||
		draft.darkLink != strings.TrimSpace(classic.Dark.Link) ||
		draft.lightSurface != strings.TrimSpace(classic.Light.Surface) ||
		draft.darkSurface != strings.TrimSpace(classic.Dark.Surface) {
		t.Fatalf("copy lost scheme fields: %+v", draft)
	}
	s.claudePaletteDraftSave()
	stored, ok := s.preferences.ClaudeCustomPalettes[draft.id]
	if !ok {
		t.Fatal("the copied palette did not save")
	}
	if stored.Dark.Text != classic.Dark.Text || stored.Dark.Link != classic.Dark.Link ||
		stored.Dark.Surface != classic.Dark.Surface ||
		stored.Light.Text != classic.Light.Text || stored.Light.Link != classic.Light.Link ||
		stored.Light.Surface != classic.Light.Surface {
		t.Fatalf("save folded the schemes together: %+v", stored)
	}
}

// the painted theme: canvas, text, link and accent all follow, and the
// classic still answers exactly like increment 1.
func TestClaudePaletteThemeSelection(t *testing.T) {
	restore := claudeOptionsSnapshot()
	defer setClaudeAppearanceOptions(restore)
	light := claudeThemePalette(false, false, false)
	if light.background != ui.Hex("#ffffff") || light.linkColor != ui.Hex("#184f95") {
		t.Fatal("the classic palette must keep the increment-1 light colours")
	}
	dark := claudeThemePalette(true, false, false)
	if dark.background != ui.Hex("#191919") || dark.linkColor != ui.Hex("#8ab4f8") {
		t.Fatal("the classic palette must keep the increment-1 dark colours")
	}
	setClaudeAppearanceOptions(claudeAppearanceOptions{
		paletteID: "forest",
		width:     claudeWidthAdaptive,
	})
	forest := claudeThemePalette(false, false, false)
	forestDef := claudeBuiltinPalettes[2]
	if forest.background != ui.Hex(forestDef.Light.Canvas) ||
		forest.text != ui.Hex(forestDef.Light.Text) ||
		forest.linkColor != ui.Hex(forestDef.Light.Link) ||
		forest.accent != ui.Hex(forestDef.Accent) {
		t.Fatal("the forest palette must repaint canvas, text, link and accent")
	}
	if claudeLinkColor(forest) != forest.linkColor {
		t.Fatal("claudeLinkColor must read the palette's own link colour")
	}
}

// TestClaudeCustomPaletteTheme proves a user palette paints the same fields,
// and that an unusable value falls back instead of panicking.
func TestClaudeCustomPaletteTheme(t *testing.T) {
	restore := claudeOptionsSnapshot()
	defer setClaudeAppearanceOptions(restore)
	custom := claudePaletteDef{
		ID:     "custom-test",
		Name:   "Test",
		Accent: "#112233",
		Light:  claudeColorScheme{Canvas: "#fefefe", Text: "#010101", Link: "#0a3f7a"},
		Dark:   claudeColorScheme{Canvas: "#0e0e0e", Text: "#eeeeee", Link: "#9ac0e0"},
	}
	setClaudeAppearanceOptions(claudeAppearanceOptions{
		paletteID: custom.ID,
		custom:    map[string]claudePaletteDef{custom.ID: custom},
		width:     claudeWidthAdaptive,
	})
	light := claudeThemePalette(false, false, false)
	if light.background != ui.Hex("#fefefe") || light.text != ui.Hex("#010101") {
		t.Fatal("the custom palette must repaint the light canvas and text")
	}
	if light.linkColor != ui.Hex("#0a3f7a") || light.accent != ui.Hex("#112233") {
		t.Fatal("the custom palette must repaint link and accent")
	}
	dark := claudeThemePalette(true, false, false)
	if dark.background != ui.Hex("#0e0e0e") || dark.linkColor != ui.Hex("#9ac0e0") {
		t.Fatal("the custom palette must repaint the dark canvas and link")
	}
	broken := claudePaletteDef{
		ID:     "custom-broken",
		Name:   "Broken",
		Accent: "not-a-colour",
		Light:  claudeColorScheme{Canvas: "zzz"},
		Dark:   claudeColorScheme{Canvas: "zzz"},
	}
	setClaudeAppearanceOptions(claudeAppearanceOptions{
		paletteID: broken.ID,
		custom:    map[string]claudePaletteDef{broken.ID: broken},
		width:     claudeWidthAdaptive,
	})
	recovered := claudeThemePalette(false, false, false)
	if recovered.background == (ui.Color{}) {
		t.Fatal("a broken palette must fall back to usable colours")
	}
}

// TestClaudeWidthMetrics covers the width choices: every choice owns its cap
// and follows the window, so the column is real min(available, cap) and
// compact is never wider than the adaptive ceiling on a small stage.
func TestClaudeWidthMetrics(t *testing.T) {
	restore := claudeOptionsSnapshot()
	defer setClaudeAppearanceOptions(restore)
	cases := []struct {
		width    claudeWidthMode
		maxWidth float32
	}{
		{claudeWidthCompact, claudeWidthCompactMax},
		{claudeWidthAdaptive, claudeWidthAdaptiveMax},
		{claudeWidthWide, claudeWidthWideMax},
	}
	for _, choice := range cases {
		setClaudeAppearanceOptions(claudeAppearanceOptions{
			paletteID: claudeBuiltinPalettes[0].ID,
			width:     choice.width,
		})
		p := claudeThemePalette(false, false, false)
		if !p.chatContentFollowsWindow || p.chatContentMaxWidth != choice.maxWidth ||
			p.chatContentWidth != choice.maxWidth {
			t.Fatalf("width %s: follows=%v max=%v width=%v", choice.width,
				p.chatContentFollowsWindow, p.chatContentMaxWidth, p.chatContentWidth)
		}
	}
}

// TestClaudeSerifBodyChoice covers the serif/sans family on the palette.
func TestClaudeSerifBodyChoice(t *testing.T) {
	restore := claudeOptionsSnapshot()
	defer setClaudeAppearanceOptions(restore)
	setClaudeAppearanceOptions(claudeAppearanceOptions{
		paletteID: claudeBuiltinPalettes[0].ID,
		width:     claudeWidthAdaptive,
		serif:     false,
	})
	if claudeThemePalette(false, false, false).chatFontFamily != "" {
		t.Fatal("sans body must keep the system default family")
	}
	setClaudeAppearanceOptions(claudeAppearanceOptions{
		paletteID: claudeBuiltinPalettes[0].ID,
		width:     claudeWidthAdaptive,
		serif:     true,
	})
	if claudeThemePalette(false, false, false).chatFontFamily != claudeSerifFontFamily {
		t.Fatal("serif body must carry the serif family")
	}
}

// TestClaudePaletteNormalizeAndID covers hex folding and id minting.
func TestClaudePaletteNormalizeAndID(t *testing.T) {
	def := normalizeClaudePaletteDef(claudePaletteDef{
		ID:     "  custom-x  ",
		Name:   "  X  ",
		Accent: "  #D97757  ",
		Light:  claudeColorScheme{Canvas: "#FEFEFE", Text: "garbage", Link: "#0a3f7a"},
		Dark:   claudeColorScheme{Canvas: "#0e0e0e"},
	})
	if def.ID != "custom-x" || def.Name != "X" || def.Accent != "#d97757" {
		t.Fatalf("normalize folded fields wrong: %+v", def)
	}
	if def.Light.Canvas != "#fefefe" {
		t.Fatalf("canvas not lowercased: %q", def.Light.Canvas)
	}
	if def.Light.Text != "#161616" {
		t.Fatalf("an invalid text colour must fall back: %q", def.Light.Text)
	}
	if id := newClaudeCustomID(); id == "" || id[:7] != "custom-" {
		t.Fatalf("custom id %q is malformed", id)
	}
}

// TestClaudePaletteCRUDPersistence walks create, update and delete through a
// real preferences store, then reloads to prove persistence.
func TestClaudePaletteCRUDPersistence(t *testing.T) {
	dir := t.TempDir()
	configDir := t.TempDir()
	_ = dir
	state := &appState{preferencesStore: newByopPreferencesStore(configDir)}
	state.preferences = defaultByopPreferences()

	def := claudePaletteDef{
		ID:     "custom-mint",
		Name:   "Mint",
		Accent: "#2f6d45",
		Light:  claudeColorScheme{Canvas: "#f7faf6", Text: "#1e2a20", Link: "#2f6d45"},
		Dark:   claudeColorScheme{Canvas: "#141a15", Text: "#e8efe9", Link: "#8fc7a3"},
	}
	if err := state.upsertClaudeCustomPalette(def); err != nil {
		t.Fatal(err)
	}
	state.setClaudePalette(def.ID)
	state.setClaudeWidth(claudeWidthWide)
	state.setClaudeSerifBody(true)
	state.setClaudeDisplayName("My Workbench")

	store := newByopPreferencesStore(configDir)
	reloaded, warning := store.load()
	if warning != "" {
		t.Fatal(warning)
	}
	if reloaded.ClaudePalette != def.ID {
		t.Fatalf("reloaded selection = %q", reloaded.ClaudePalette)
	}
	stored, ok := reloaded.ClaudeCustomPalettes[def.ID]
	if !ok || stored.Name != "Mint" || stored.Accent != "#2f6d45" {
		t.Fatalf("custom palette not persisted: %+v", stored)
	}
	if reloaded.ClaudeWidth != string(claudeWidthWide) || reloaded.ClaudeSerifBody == nil || !*reloaded.ClaudeSerifBody {
		t.Fatalf("width/serif not persisted: %q %v", reloaded.ClaudeWidth, reloaded.ClaudeSerifBody)
	}
	if reloaded.ClaudeDisplayName != "My Workbench" {
		t.Fatalf("display name not persisted: %q", reloaded.ClaudeDisplayName)
	}
	// Update: rename through the store, then reload.
	def.Name = "Mint II"
	if err := state.upsertClaudeCustomPalette(def); err != nil {
		t.Fatal(err)
	}
	store2 := newByopPreferencesStore(configDir)
	reloaded2, _ := store2.load()
	if reloaded2.ClaudeCustomPalettes[def.ID].Name != "Mint II" {
		t.Fatal("the rename did not persist")
	}
	// Delete: the selection rolls back to the classic.
	if err := state.deleteClaudeCustomPalette(def.ID); err != nil {
		t.Fatal(err)
	}
	store3 := newByopPreferencesStore(configDir)
	reloaded3, _ := store3.load()
	if _, ok := reloaded3.ClaudeCustomPalettes[def.ID]; ok {
		t.Fatal("the deleted palette survived")
	}
	if reloaded3.ClaudePalette != claudeBuiltinPalettes[0].ID {
		t.Fatalf("selection after delete = %q, want the classic", reloaded3.ClaudePalette)
	}
}

// TestClaudeOptionsFromPreferences covers the snapshot folding, including the
// rollback when the saved palette id no longer resolves.
func TestClaudeOptionsFromPreferences(t *testing.T) {
	preferences := defaultByopPreferences()
	preferences.ClaudePalette = "gone"
	preferences.ClaudeWidth = " compact "
	options := claudeOptionsFromPreferences(preferences)
	if options.paletteID != claudeBuiltinPalettes[0].ID {
		t.Fatalf("an unresolved id must fall back, got %q", options.paletteID)
	}
	if options.width != claudeWidthCompact {
		t.Fatalf("width not normalized: %q", options.width)
	}
	preferences.ClaudePalette = "claude"
	if claudeOptionsFromPreferences(preferences).paletteID != "claude" {
		t.Fatal("the classic id must resolve")
	}
}

// TestClaudeDisplayLabel covers the editable display name.
func TestClaudeDisplayLabel(t *testing.T) {
	state := &appState{}
	if state.claudeDisplayLabel() != "BYOP" {
		t.Fatalf("default display label = %q", state.claudeDisplayLabel())
	}
	state.preferences.ClaudeDisplayName = "  Workbench  "
	if state.claudeDisplayLabel() != "Workbench" {
		t.Fatal("the display label must follow the saved name")
	}
}

// TestClaudeSearchTailScan covers the tail of a big file: the needle lives
// in the last megabyte.
func TestClaudeSearchTailScan(t *testing.T) {
	dir, err := os.MkdirTemp("", "claude-tail-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "big.jsonl")
	var content []byte
	content = append(content, []byte("{\"type\":\"message\",\"message\":{\"role\":\"user\",\"content\":\"padding\"}}\n")...)
	for len(content) < claudeSessionSearchBodyLimit+4096 {
		content = append(content, []byte("{\"type\":\"message\",\"message\":{\"role\":\"user\",\"content\":\"more padding to push the tail out of reach of a head-only scan\"}}\n")...)
	}
	content = append(content, []byte("{\"type\":\"message\",\"message\":{\"role\":\"assistant\",\"content\":[{\"type\":\"text\",\"text\":\"quicksilver mine at the end\"}]}}\n")...)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	_ = time.Now
	if !claudeSessionVisibleTextContains(path, "quicksilver") {
		t.Fatal("the tail scan missed a needle beyond the first megabyte")
	}
	if claudeSessionVisibleTextContains(path, "quicksilver mine at the head") {
		t.Fatal("the tail scan must not claim absent text")
	}
}
