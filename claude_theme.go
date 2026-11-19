// Seat A (P33): the Claude Style appearance preset's theme. The colours come
// from the published claude card in dsh-claude-style's token table
// (docs reference, lines 90 and 310): the public behaviour and colour values
// only, rendered natively with MyGo. Seat B (chat area) builds against the
// names here and never edits this file.

package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// claudeAccent is the preset's terracotta accent, shared by both schemes.
const claudeAccent = "#d97757"

// claudeThemePalette resolves the Claude Style palette per the token table:
// a white (light) or #191919 (dark) canvas, a near-white #fafafa / #1f1f1f
// sidebar, the scheme's link blue, and the terracotta accent. All surfaces
// are opaque: like BoardUI, the preset uses no glass and no wallpaper, so
// reduceTransparency does not change anything.
func claudeThemePalette(dark, high, reduceTransparency bool) palette {
	p := palette{
		preset:             appearancePresetClaude,
		visualMetrics:      metricsForAppearancePreset(appearancePresetClaude),
		dark:               dark,
		highContrast:       high,
		reduceTransparency: reduceTransparency,
	}
	if dark {
		p.background = ui.Hex("#191919")
		p.surface = ui.Hex("#1f1f1f")
		p.surfaceSubtle = ui.Hex("#262626")
		p.surfaceHover = ui.RGBA(255, 255, 255, .06)
		p.surfacePressed = ui.RGBA(255, 255, 255, .10)
		p.border = ui.Hex("#343434")
		p.borderStrong = ui.Hex("#5a5a5a")
		p.text = ui.Hex("#fdfdfd")
		p.muted = ui.Hex("#b3aeab")
		p.selection = ui.RGBA(138, 180, 248, .32)
		p.readingSurface = p.background
		p.raisedSurface = ui.RGBA(255, 255, 255, .06)
		p.composerSurface = ui.Hex("#232323")
		p.scrollbar = ui.RGBA(255, 255, 255, .18)
		p.shadow = ui.RGBA(0, 0, 0, .20)
		p.shadowCard = ui.RGBA(0, 0, 0, .14)
		p.shadowOverlay = ui.RGBA(0, 0, 0, .30)
		p.shadowStage = ui.RGBA(0, 0, 0, .30)
	} else {
		p.background = ui.Hex("#ffffff")
		p.surface = ui.Hex("#fafafa")
		p.surfaceSubtle = ui.Hex("#f0efee")
		p.surfaceHover = ui.Hex("#f0efee")
		p.surfacePressed = ui.Hex("#e5e3e1")
		p.border = ui.Hex("#e5e3e1")
		p.borderStrong = ui.Hex("#c9c5c2")
		p.text = ui.Hex("#161616")
		p.muted = ui.Hex("#6e6a67")
		p.selection = ui.RGBA(24, 79, 149, .18)
		p.readingSurface = p.background
		p.raisedSurface = ui.Hex("#f4f2f3")
		p.composerSurface = ui.Hex("#ffffff")
		p.scrollbar = ui.RGBA(0, 0, 0, .18)
		p.shadow = ui.RGBA(0, 0, 0, .08)
		p.shadowCard = ui.RGBA(0, 0, 0, .06)
		p.shadowOverlay = ui.RGBA(0, 0, 0, .12)
		p.shadowStage = ui.RGBA(0, 0, 0, .12)
	}
	if high {
		if dark {
			p.muted = ui.Hex("#d6d2cf")
			p.border = ui.Hex("#8f8b88")
			p.borderStrong = ui.Hex("#8f8b88")
		} else {
			p.muted = ui.Hex("#3d3a38")
			p.border = ui.Hex("#8f8b88")
			p.borderStrong = ui.Hex("#8f8b88")
		}
	}
	// P33 increment 2: the selected palette (built-in or user-created) swaps
	// the canvas, its sidebar surface, the text and the link colour, and the
	// accent becomes the palette's own. Everything stays opaque.
	if def, ok := claudeSelectedPalette(dark); ok {
		scheme := claudeSchemeFor(def, dark)
		fallbackSurface := "#f4f2f3"
		fallbackText := "#161616"
		fallbackCanvas := "#ffffff"
		if dark {
			fallbackSurface = "#232323"
			fallbackText = "#fdfdfd"
			fallbackCanvas = "#191919"
		}
		p.background = claudeColor(scheme.Canvas, fallbackCanvas)
		p.readingSurface = p.background
		surface := strings.TrimSpace(scheme.Surface)
		if surface == "" {
			surface = scheme.Canvas
		}
		p.surface = claudeColor(surface, fallbackSurface)
		p.raisedSurface = p.surface
		p.text = claudeColor(scheme.Text, fallbackText)
		p.linkColor = claudeColor(scheme.Link, claudeLinkHexFallback(dark))
		if strings.TrimSpace(def.Accent) != "" {
			p.accent = claudeColor(def.Accent, claudeAccent)
		}
	}
	p.accentHover = claudeShadeValue(p.accent, 0.92)
	p.accentPressed = claudeShadeValue(p.accent, 0.80)
	// The accent is decorative; the preset's readable accent ink is its link
	// colour, so text on or in place of the accent uses claudeLinkColor.
	p.accentText = claudeLinkColor(p)
	p.onAccent = claudeOnAccentColor(p.accent)
	p.focus = p.accent
	if dark {
		p.danger = ui.Hex("#ff8f78")
		p.dangerText = ui.Hex("#ff8f78")
		p.success = ui.Hex("#7fcfae")
		p.successText = ui.Hex("#7fcfae")
		p.warning = ui.Hex("#d9a521")
		p.warningText = ui.Hex("#d9a521")
	} else {
		p.danger = ui.Hex("#b3402f")
		p.dangerText = ui.Hex("#8c2c1f")
		p.success = ui.Hex("#3f8f6f")
		p.successText = ui.Hex("#2c6a50")
		p.warning = ui.Hex("#b8860b")
		p.warningText = ui.Hex("#8a6606")
	}
	p.popoverTint = p.composerSurface
	p.popoverBorder = p.border
	// Claude Style uses no glass, but the palette must fill the field so the
	// old glass call sites still compile.
	p.glassTint = p.surface
	// P33: conversation typography — 16px body, 1.55 line height, 14px code.
	p.chatFont = chatFontClaude
	p.chatLineHeight = chatLineClaude
	p.chatCodeFont = chatCodeClaude
	// P33 increment 2: the serif body choice rides on the palette marker; it
	// only reaches the conversation body via claudeConfigureMarkdown, never
	// the global control font.
	if claudeOptionsSnapshot().serif {
		p.chatFontFamily = claudeSerifFontFamily
	}
	// P33 increment 2: the reading-column width choice — compact, adaptive or
	// wide. The column follows the window at every choice, so each sets both
	// the cap and the content width; chatContentColumnWidth then takes
	// min(cap, available) so a narrow window still narrows the column.
	switch claudeOptionsSnapshot().width {
	case claudeWidthCompact:
		p.chatContentWidth = claudeWidthCompactMax
		p.chatContentMaxWidth = claudeWidthCompactMax
		p.chatHorizontalPadding = 24
	case claudeWidthWide:
		p.chatContentWidth = claudeWidthWideMax
		p.chatContentMaxWidth = claudeWidthWideMax
		p.chatHorizontalPadding = 24
	default:
		p.chatContentWidth = claudeWidthAdaptiveMax
		p.chatContentMaxWidth = claudeWidthAdaptiveMax
	}
	applyPluginThemeOverlay(&p)
	return p
}

// claudeLinkHexFallback is the classic scheme's link colour, used when a
// palette's own link field is unusable.
func claudeLinkHexFallback(dark bool) string {
	if dark {
		return "#8ab4f8"
	}
	return "#184f95"
}

// claudeLinkColor reads the preset's link colour for a palette: the selected
// palette's link field, or the classic scheme's #184f95 (light) and #8ab4f8
// (dark) when the palette leaves it unset. Seat B calls this for markdown
// links so the two seats cannot drift apart.
func claudeLinkColor(p palette) ui.Color {
	if p.linkColor.A != 0 {
		return p.linkColor
	}
	return ui.Hex(claudeLinkHexFallback(p.dark))
}

// claudeShadeValue darkens a resolved colour for the hover/pressed steps:
// factor 1 keeps the colour, smaller factors pull it toward black.
func claudeShadeValue(color ui.Color, factor float64) ui.Color {
	return ui.RGBA(
		uint8(float64(color.R)*factor),
		uint8(float64(color.G)*factor),
		uint8(float64(color.B)*factor),
		1,
	)
}
