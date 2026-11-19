// P33 · Seat A increment 2: the Claude Style preset's settings rows — the
// editable display name, the reading-column width, the serif/sans body and
// the palette CRUD (six built-in palettes beside user-created ones with
// light/dark canvas, accent, text and link colours). Everything persists
// through the same preference patch mechanism the other rows use.

package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
	lu "github.com/oneo-me/onevra/source/icons/lucide"
)

// settingsClaudeSectionV12 renders the preset's own rows, only when the
// Claude Style preset is active; the other presets never see them.
func (s *appState) settingsClaudeSectionV12(c *ui.Context, p palette) {
	settingsRowV12(c, p,
		text("claudeDisplayNameTitle"), text("claudeDisplayNameDescription"),
		func() { s.settingsClaudeDisplayNameV12(c, p) })
	settingsRowV12(c, p,
		text("claudeWidthTitle"), text("claudeWidthDescription"),
		func() { s.settingsClaudeWidthV12(c, p) })
	settingsRowV12(c, p,
		text("claudeSerifTitle"), text("claudeSerifDescription"),
		func() { s.settingsClaudeSerifV12(c, p) })
	settingsRowV12(c, p,
		text("claudePaletteTitle"), text("claudePaletteDescription"),
		func() { s.settingsClaudePalettesV12(c, p) })
	if s.claudePaletteDraft != nil {
		ui.Column(c).FillWidth().Padding(8, 0).Gap(8).Children(func() {
			s.settingsClaudePaletteEditorV12(c, p, s.claudePaletteDraft)
		})
	}
}

// settingsClaudeDisplayNameV12 edits the sidebar display name in place; the
// value persists on Enter and falls back to the built-in Pi brand when empty.
func (s *appState) settingsClaudeDisplayNameV12(c *ui.Context, p palette) {
	input := ui.TextInputBase(c.Key("claude-display-name"), &s.claudeDisplayNameDraft).
		Height(28).Width(220).Padding(0, 8).Radius(6).
		Border(0.5, p.border).Background(p.background).
		FontSize(12).TextColor(p.text).
		Label(text("claudeDisplayNameTitle")).
		Placeholder(text("claudeDisplayNamePlaceholder"))
	if input.Focused() {
		input.BorderColor(p.focus)
	}
	if input.Submitted() {
		s.setClaudeDisplayName(s.claudeDisplayNameDraft)
	}
}

// settingsClaudeWidthV12 is the reading-column choice: compact, adaptive or
// wide, each changing the actual column the conversation draws in.
func (s *appState) settingsClaudeWidthV12(c *ui.Context, p palette) {
	settingsSegmentV12(c, p, func() {
		for _, choice := range []struct {
			width claudeWidthMode
			label string
		}{
			{claudeWidthCompact, text("claudeWidthCompact")},
			{claudeWidthAdaptive, text("claudeWidthAdaptive")},
			{claudeWidthWide, text("claudeWidthWide")},
		} {
			selected := claudeOptionsSnapshot().width == choice.width
			s.settingsChoiceSegmentButtonV12(c, p, "claude-width-"+string(choice.width),
				choice.label, selected, func() { s.setClaudeWidth(choice.width) })
		}
	})
}

// settingsClaudeSerifV12 switches the conversation body between the serif
// and sans-serif families.
func (s *appState) settingsClaudeSerifV12(c *ui.Context, p palette) {
	settingsSegmentV12(c, p, func() {
		s.settingsChoiceSegmentButtonV12(c, p, "claude-serif-sans",
			text("claudeSerifSans"), !claudeOptionsSnapshot().serif,
			func() { s.setClaudeSerifBody(false) })
		s.settingsChoiceSegmentButtonV12(c, p, "claude-serif-serif",
			text("claudeSerifSerif"), claudeOptionsSnapshot().serif,
			func() { s.setClaudeSerifBody(true) })
	})
}

// settingsClaudePalettesV12 draws the palette chips (six built-ins plus the
// user palettes) and the CRUD buttons; the open draft renders below the row.
func (s *appState) settingsClaudePalettesV12(c *ui.Context, p palette) {
	selected := claudeOptionsSnapshot().paletteID
	ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
		for _, def := range claudeBuiltinPalettes {
			s.claudePaletteChipV12(c, p, def.ID, def.Name, def.ID == selected, true)
		}
		for _, def := range claudeCustomPaletteList(s.preferences.ClaudeCustomPalettes) {
			s.claudePaletteChipV12(c, p, def.ID, def.Name, def.ID == selected, false)
		}
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(8, 0, 0, 0).Children(func() {
		newButton := ui.ButtonBase(c.Key("claude-palette-new")).Height(28).
			Padding(0, 10).Radius(6).Background(p.text.Alpha(.06)).
			Cursor(ui.CursorPointer).Label(text("claudePaletteNew"))
		newButton.Children(func() {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, lu.Plus()).Size(12, 12).TextColor(p.muted)
				ui.Text(c, text("claudePaletteNew")).FontSize(p.captionFont).
					TextColor(p.muted)
			})
		})
		if newButton.Clicked() {
			s.claudeBeginPaletteDraft(nil)
		}
		if edit := claudePaletteByID(s.preferences.ClaudeCustomPalettes, selected); edit != nil {
			editButton := ui.ButtonBase(c.Key("claude-palette-edit")).Height(28).
				Padding(0, 10).Radius(6).Background(p.text.Alpha(.06)).
				Cursor(ui.CursorPointer).Label(text("claudePaletteEdit"))
			editButton.Children(func() {
				ui.Text(c, text("claudePaletteEdit")).FontSize(p.captionFont).TextColor(p.muted)
			})
			if editButton.Clicked() {
				s.claudeBeginPaletteDraft(edit)
			}
			deleteButton := ui.ButtonBase(c.Key("claude-palette-delete")).Height(28).
				Padding(0, 10).Radius(6).Background(p.text.Alpha(.06)).
				Cursor(ui.CursorPointer).Label(text("claudePaletteDelete"))
			deleteButton.Children(func() {
				ui.Text(c, text("claudePaletteDelete")).FontSize(p.captionFont).
					TextColor(p.dangerText)
			})
			if deleteButton.Clicked() {
				s.claudePaletteDraft = nil
				if err := s.deleteClaudeCustomPalette(edit.ID); err != nil {
					s.showNotice(text("noticePreferenceSaveAppearance"))
				}
			}
		} else {
			// A built-in palette can only be copied into a new custom one.
			copyButton := ui.ButtonBase(c.Key("claude-palette-copy")).Height(28).
				Padding(0, 10).Radius(6).Background(p.text.Alpha(.06)).
				Cursor(ui.CursorPointer).Label(text("claudePaletteCopy"))
			copyButton.Children(func() {
				ui.Text(c, text("claudePaletteCopy")).FontSize(p.captionFont).TextColor(p.muted)
			})
			if copyButton.Clicked() {
				copied := claudeSelectedPaletteForCopy()
				s.claudeBeginPaletteDraft(&copied)
			}
		}
	})
}

// claudePaletteChipV12 is one selectable chip: the palette name over its own
// accent swatch, highlighted when selected.
func (s *appState) claudePaletteChipV12(
	c *ui.Context,
	p palette,
	id, name string,
	selected, builtin bool,
) {
	background, textColor := ui.Color{}, p.muted
	if selected {
		background, textColor = p.text.Alpha(.14), p.text
	}
	chip := ui.ButtonBase(c.Key("claude-palette-"+id)).Height(28).Padding(0, 10).
		Radius(6).Background(background).Cursor(ui.CursorPointer).Label(name)
	if chip.Hovered() && !selected {
		chip.Background(p.text.Alpha(.09))
	}
	chip.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			swatch := s.claudePaletteSwatch(id)
			ui.Box(c).Size(10, 10).Radius(3).Background(swatch)
			ui.Text(c, name).FontSize(p.captionFont).FontWeight(500).TextColor(textColor)
			if builtin {
				ui.Text(c, text("claudePaletteBuiltInBadge")).FontSize(10).
					TextColor(p.muted)
			}
		})
	})
	if chip.Clicked() {
		s.setClaudePalette(id)
	}
}

// claudePaletteSwatch resolves one palette's accent for the chip swatch.
func (s *appState) claudePaletteSwatch(id string) ui.Color {
	for _, def := range claudeBuiltinPalettes {
		if def.ID == id {
			return claudeColor(def.Accent, claudeAccent)
		}
	}
	if def := claudePaletteByID(s.preferences.ClaudeCustomPalettes, id); def != nil {
		return claudeColor(def.Accent, claudeAccent)
	}
	return ui.Hex(claudeAccent)
}

// settingsClaudePaletteEditorV12 is the draft form: the name plus the five
// colour fields, Save/Cancel and, for an existing custom palette, Delete.
func (s *appState) settingsClaudePaletteEditorV12(c *ui.Context, p palette, draft *claudePaletteDraft) {
	ui.TextInputBase(c.Key("claude-palette-name"), &draft.name).
		Height(28).Width(220).Padding(0, 8).Radius(6).
		Border(0.5, p.border).Background(p.background).
		FontSize(12).TextColor(p.text).
		Label(text("claudePaletteNameLabel")).
		Placeholder(text("claudePaletteNamePlaceholder"))
	for _, field := range []struct {
		key   string
		label string
	}{
		{"lightCanvas", "claudePaletteLightCanvas"},
		{"lightSurface", "claudePaletteLightSurface"},
		{"lightText", "claudePaletteLightText"},
		{"lightLink", "claudePaletteLightLink"},
		{"darkCanvas", "claudePaletteDarkCanvas"},
		{"darkSurface", "claudePaletteDarkSurface"},
		{"darkText", "claudePaletteDarkText"},
		{"darkLink", "claudePaletteDarkLink"},
		{"accent", "claudePaletteAccent"},
	} {
		field := field
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Text(c, text(field.label)).FontSize(p.captionFont).TextColor(p.muted).
				MinWidth(160)
			value := claudePaletteDraftField(draft, field.key)
			input := ui.TextInputBase(c.Key("claude-palette-"+field.key), value).
				Height(28).Width(120).Padding(0, 8).Radius(6).
				Border(0.5, p.border).Background(p.background).
				FontSize(12).Font("monospace").TextColor(p.text)
			if input.Focused() {
				input.BorderColor(p.focus)
			}
			swatch := claudeColor(*value, "")
			if swatch.A != 0 {
				ui.Box(c).Size(14, 14).Radius(4).Background(swatch)
			}
		})
	}
	if draft.error != "" {
		ui.Text(c, draft.error).FontSize(p.captionFont).LineHeight(1.4).
			TextColor(p.dangerText).Wrap()
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		save := ui.ButtonBase(c.Key("claude-palette-save")).Height(28).
			Padding(0, 12).Radius(6).Background(p.accent).
			Cursor(ui.CursorPointer).Label(text("claudePaletteSave"))
		save.Children(func() {
			ui.Text(c, text("claudePaletteSave")).FontSize(p.captionFont).
				FontWeight(500).TextColor(p.onAccent)
		})
		if save.Clicked() {
			s.claudePaletteDraftSave()
		}
		cancel := ui.ButtonBase(c.Key("claude-palette-cancel")).Height(28).
			Padding(0, 12).Radius(6).Background(p.text.Alpha(.06)).
			Cursor(ui.CursorPointer).Label(text("claudePaletteCancel"))
		cancel.Children(func() {
			ui.Text(c, text("claudePaletteCancel")).FontSize(p.captionFont).
				TextColor(p.muted)
		})
		if cancel.Clicked() {
			s.claudePaletteDraft = nil
			s.invalidateUI()
		}
	})
}

// claudePaletteDraftField returns the pointer of one draft colour field so
// the editor can bind the input straight to it.
func claudePaletteDraftField(draft *claudePaletteDraft, key string) *string {
	switch key {
	case "lightCanvas":
		return &draft.lightCanvas
	case "lightSurface":
		return &draft.lightSurface
	case "lightText":
		return &draft.lightText
	case "lightLink":
		return &draft.lightLink
	case "darkCanvas":
		return &draft.darkCanvas
	case "darkSurface":
		return &draft.darkSurface
	case "darkText":
		return &draft.darkText
	case "darkLink":
		return &draft.darkLink
	default:
		return &draft.accent
	}
}

// claudeBeginPaletteDraft opens the editor: with a palette it edits that
// custom entry in place; with nil it copies the selected palette (built-in
// or not) into a brand-new custom palette.
func (s *appState) claudeBeginPaletteDraft(def *claudePaletteDef) {
	draft := &claudePaletteDraft{}
	var source *claudePaletteDef
	if def != nil {
		draft.name = textArgs("claudePaletteCopyOf", map[string]any{"name": def.Name})
		source = def
	} else {
		copied := claudeSelectedPaletteForCopy()
		draft.name = textArgs("claudePaletteCopyOf", map[string]any{"name": copied.Name})
		source = &copied
	}
	if def != nil && claudePaletteByID(s.preferences.ClaudeCustomPalettes, def.ID) != nil {
		draft.id = def.ID
		draft.name = def.Name
		draft.existing = true
	}
	if source != nil {
		draft.lightCanvas = strings.TrimSpace(source.Light.Canvas)
		draft.lightSurface = strings.TrimSpace(source.Light.Surface)
		draft.lightText = strings.TrimSpace(source.Light.Text)
		draft.lightLink = strings.TrimSpace(source.Light.Link)
		draft.darkCanvas = strings.TrimSpace(source.Dark.Canvas)
		draft.darkSurface = strings.TrimSpace(source.Dark.Surface)
		draft.darkText = strings.TrimSpace(source.Dark.Text)
		draft.darkLink = strings.TrimSpace(source.Dark.Link)
		draft.accent = strings.TrimSpace(source.Accent)
	}
	if draft.id == "" {
		draft.id = newClaudeCustomID()
	}
	s.claudePaletteDraft = draft
	s.invalidateUI()
}

// claudeOnAccentColor answers the ink that sits on filled-accent controls:
// white only when it clears the 4.5:1 text floor on the palette's accent,
// otherwise the scheme's own dark text ink. Terracotta under white is about
// 3.1:1, so a light accent gets dark ink instead of an unreadable wash.
func claudeOnAccentColor(accent ui.Color) ui.Color {
	white := ui.Color{R: 255, G: 255, B: 255, A: 255}
	if wcagContrast(white, accent) >= 4.5 {
		return white
	}
	return ui.Color{R: 0x16, G: 0x16, B: 0x16, A: 255}
}

// claudeSelectedPaletteForCopy resolves the palette the user would copy: the
// selection, resolved like the theme resolves it.
func claudeSelectedPaletteForCopy() claudePaletteDef {
	def, _ := claudeSelectedPalette(false)
	return def
}

// claudePaletteDraftSave validates the draft, stores it as a custom palette
// and selects it; a broken field keeps the editor open with the reason.
func (s *appState) claudePaletteDraftSave() {
	draft := s.claudePaletteDraft
	if draft == nil {
		return
	}
	for _, field := range []struct {
		key, label string
		value      string
	}{
		{"lightCanvas", "claudePaletteLightCanvas", strings.TrimSpace(draft.lightCanvas)},
		{"lightText", "claudePaletteLightText", strings.TrimSpace(draft.lightText)},
		{"lightLink", "claudePaletteLightLink", strings.TrimSpace(draft.lightLink)},
		{"darkCanvas", "claudePaletteDarkCanvas", strings.TrimSpace(draft.darkCanvas)},
		{"darkText", "claudePaletteDarkText", strings.TrimSpace(draft.darkText)},
		{"darkLink", "claudePaletteDarkLink", strings.TrimSpace(draft.darkLink)},
		{"accent", "claudePaletteAccent", strings.TrimSpace(draft.accent)},
	} {
		if _, err := parseHexColor(field.value); err != nil {
			draft.error = textArgs("claudePaletteError", map[string]any{
				"field": text(field.label),
			})
			s.invalidateUI()
			return
		}
	}
	// The surfaces may stay empty — the canvas paints flat then — but a
	// filled surface must still be a valid hex.
	for key, value := range map[string]string{
		"lightSurface": strings.TrimSpace(draft.lightSurface),
		"darkSurface":  strings.TrimSpace(draft.darkSurface),
	} {
		if value == "" {
			continue
		}
		if _, err := parseHexColor(value); err != nil {
			label := text("claudePaletteLightSurface")
			if key == "darkSurface" {
				label = text("claudePaletteDarkSurface")
			}
			draft.error = textArgs("claudePaletteError", map[string]any{"field": label})
			s.invalidateUI()
			return
		}
	}
	name := strings.TrimSpace(draft.name)
	if name == "" {
		name = textArgs("claudePaletteCustomName", map[string]any{
			"number": len(s.preferences.ClaudeCustomPalettes) + 1,
		})
	}
	def := claudePaletteDef{
		ID:     draft.id,
		Name:   name,
		Accent: strings.TrimSpace(draft.accent),
		Light: claudeColorScheme{
			Canvas:  strings.TrimSpace(draft.lightCanvas),
			Surface: strings.TrimSpace(draft.lightSurface),
			Text:    strings.TrimSpace(draft.lightText),
			Link:    strings.TrimSpace(draft.lightLink),
		},
		Dark: claudeColorScheme{
			Canvas:  strings.TrimSpace(draft.darkCanvas),
			Surface: strings.TrimSpace(draft.darkSurface),
			Text:    strings.TrimSpace(draft.darkText),
			Link:    strings.TrimSpace(draft.darkLink),
		},
	}
	if err := s.upsertClaudeCustomPalette(def); err != nil {
		draft.error = text("claudePaletteInvalid")
		s.invalidateUI()
		return
	}
	s.claudePaletteDraft = nil
	s.setClaudePalette(def.ID)
}

// claudeCustomPaletteList orders the user palettes stably by id so the chips
// never jump around between frames.
func claudeCustomPaletteList(custom map[string]claudePaletteDef) []claudePaletteDef {
	defs := make([]claudePaletteDef, 0, len(custom))
	for id, def := range custom {
		if !claudePaletteUsable(def) {
			continue
		}
		def.ID = id
		def.Builtin = false
		defs = append(defs, normalizeClaudePaletteDef(def))
	}
	// Insertion order in a map is unspecified; sort by id for stability.
	for i := 1; i < len(defs); i++ {
		for j := i; j > 0 && defs[j].ID < defs[j-1].ID; j-- {
			defs[j], defs[j-1] = defs[j-1], defs[j]
		}
	}
	return defs
}

// claudePaletteByID finds one user palette by id.
func claudePaletteByID(custom map[string]claudePaletteDef, id string) *claudePaletteDef {
	if def, ok := custom[id]; ok {
		return &def
	}
	return nil
}
