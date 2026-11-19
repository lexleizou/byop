package main

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestClaudePresetNormalizationAndMetrics(t *testing.T) {
	if normalizeAppearancePreset("claude") != appearancePresetClaude {
		t.Fatal("normalizeAppearancePreset(claude) != appearancePresetClaude")
	}
	if normalizeAppearancePreset(" Claude ") != appearancePresetClaude {
		t.Fatal("normalizeAppearancePreset should trim and case-fold")
	}
	m := metricsForAppearancePreset(appearancePresetClaude)
	if !m.chatContentFollowsWindow || m.chatContentMaxWidth != 960 {
		t.Fatalf("reading column: follows=%v max=%v", m.chatContentFollowsWindow, m.chatContentMaxWidth)
	}
	if m.userBubbleRadius != 16 || m.bodyFont != 16 || m.codeFont != 14 || m.shellSpacing != 0 || m.mainRadius != 0 {
		t.Fatalf("claude metrics drifted: %+v", m)
	}
	if m.navMaxWidth >= 300 {
		t.Fatalf("claude sidebar should stay narrow: navMaxWidth=%v", m.navMaxWidth)
	}
}

func TestClaudeThemePalette(t *testing.T) {
	light := claudeThemePalette(false, false, false)
	if light.background != ui.Hex("#ffffff") || light.surface != ui.Hex("#fafafa") {
		t.Fatalf("light canvas/sidebar: %v/%v", light.background, light.surface)
	}
	if light.text != ui.Hex("#161616") {
		t.Fatalf("light text: %v", light.text)
	}
	if got := claudeLinkColor(light); got != ui.Hex("#184f95") {
		t.Fatalf("light link: %v", got)
	}
	if light.accent != ui.Hex("#d97757") {
		t.Fatalf("accent: %v", light.accent)
	}
	dark := claudeThemePalette(true, false, false)
	if dark.background != ui.Hex("#191919") || dark.surface != ui.Hex("#1f1f1f") {
		t.Fatalf("dark canvas/sidebar: %v/%v", dark.background, dark.surface)
	}
	if dark.text != ui.Hex("#fdfdfd") {
		t.Fatalf("dark text: %v", dark.text)
	}
	if got := claudeLinkColor(dark); got != ui.Hex("#8ab4f8") {
		t.Fatalf("dark link: %v", got)
	}
	if dark.accentText != claudeLinkColor(dark) {
		t.Fatal("accentText must be the link colour on the claude palette")
	}
	// Claude Style is opaque and low-decoration: glass and wallpaper off.
	if glassAllowed(light) {
		t.Fatal("glassAllowed(claude) = true, want false")
	}
	if light.chatFont != chatFontClaude || light.chatLineHeight != chatLineClaude || light.chatCodeFont != chatCodeClaude {
		t.Fatal("claude chat typography drifted")
	}
	// reduceTransparency changes nothing: the preset never draws glass.
	if !claudeThemePalette(true, false, true).reduceTransparency {
		t.Fatal("reduceTransparency flag not carried")
	}
}

func TestClaudePresetRoundTrip(t *testing.T) {
	state := &appState{}
	state.preferences.AppearancePreset = string(appearancePresetClaude)
	if state.currentAppearancePreset() != appearancePresetClaude {
		t.Fatal("preset round trip lost claude")
	}
	if !state.claudePresetActive() {
		t.Fatal("claudePresetActive = false")
	}
	p := themePaletteForAppearance(appearancePresetClaude, true, false, false)
	if p.preset != appearancePresetClaude {
		t.Fatalf("themePaletteForAppearance preset = %v", p.preset)
	}
}

func TestClaudeSessionVisibleTextContains(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "session-*.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteString(`{"type":"message"}
{"type":"message","message":{"role":"user","content":"the quick Brown Fox jumps"}}`); err != nil {
		t.Fatal(err)
	}
	if !claudeSessionVisibleTextContains(file.Name(), "brown fox") {
		t.Fatal("visible-text scan missed a case-insensitive match")
	}
	if claudeSessionVisibleTextContains(file.Name(), "tortoise") {
		t.Fatal("visible-text scan found an absent needle")
	}
	if claudeSessionVisibleTextContains(file.Name()+"-missing", "anything") {
		t.Fatal("a missing file must not match")
	}
}
