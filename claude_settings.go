package main

// P33 extended: Claude preset view-mode and contextual-settings logic.
// The chat/trajectory toggle, flat/column process choice, and classic/studio
// home style are persisted through the shared preferences mechanism.

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	lu "github.com/oneo-me/onevra/source/icons/lucide"
)

// ─── Chat / Trajectory toggle ───────────────────────────────────────────────

func (s *appState) setClaudeTrajectory(on bool) {
	if s.claudeTrajectory == on {
		return
	}
	s.claudeTrajectory = on
	view := "chat"
	if on {
		view = "trajectory"
	}
	s.claudeChatView = view
	s.preferences.ClaudeChatView = view
	_ = s.persistPreferencePatch(func(p *byopPreferences) {
		p.ClaudeChatView = view
	})
	s.invalidateUI()
}

// claudeChatTrajectoryToggle renders the Chat/Trajectory segmented control
// in the Claude header area.
func (s *appState) claudeChatTrajectoryToggle(c *ui.Context, p palette) {
	chatLabel := text("claudeViewChat")
	trajLabel := text("claudeViewTrajectory")
	row := ui.Row(c).Key("claude-view-toggle").Gap(0).Shrink(0).
		Radius(6).Border(0.5, p.border).Background(p.text.Alpha(.04))
	row.Children(func() {
		chatActive := !s.claudeTrajectory
		trajActive := s.claudeTrajectory
		// Chat button
		chatColor := p.muted
		chatBg := ui.Color{}
		if chatActive {
			chatColor = p.accentText
			chatBg = p.accent.Alpha(.12)
		}
		chatBtn := ui.ButtonBase(c.Key("claude-view-chat")).Label(chatLabel).
			Height(26).Padding(0, 10).Radius(6).Shrink(0).
			Background(chatBg).TextColor(chatColor)
		if !chatActive && chatBtn.Hovered() {
			chatBtn = chatBtn.Background(p.surfaceHover)
		}
		chatBtn.Children(func() {
			components.Text(c, chatLabel).FontSize(fontSmall).
				FontWeight(500).TextColor(chatColor)
		})
		if chatBtn.Clicked() {
			s.setClaudeTrajectory(false)
		}
		// Trajectory button
		trajColor := p.muted
		trajBg := ui.Color{}
		if trajActive {
			trajColor = p.accentText
			trajBg = p.accent.Alpha(.12)
		}
		trajBtn := ui.ButtonBase(c.Key("claude-view-traj")).Label(trajLabel).
			Height(26).Padding(0, 10).Radius(6).Shrink(0).
			Background(trajBg).TextColor(trajColor)
		if !trajActive && trajBtn.Hovered() {
			trajBtn = trajBtn.Background(p.surfaceHover)
		}
		trajBtn.Children(func() {
			components.Text(c, trajLabel).FontSize(fontSmall).
				FontWeight(500).TextColor(trajColor)
		})
		if trajBtn.Clicked() {
			s.setClaudeTrajectory(true)
		}
	})
}

// ─── Flat vs Column process choice ─────────────────────────────────────────

func (s *appState) setClaudeProcessFlat(flat bool) {
	if s.claudeProcessFlat == flat {
		return
	}
	s.claudeProcessFlat = flat
	s.preferences.ClaudeProcessFlat = flat
	_ = s.persistPreferencePatch(func(p *byopPreferences) {
		p.ClaudeProcessFlat = flat
	})
	s.invalidateUI()
}

// ─── Mascot visibility ──────────────────────────────────────────────────────

func (s *appState) setClaudeMascotHidden(hidden bool) {
	if s.claudeMascotHidden == hidden {
		return
	}
	s.claudeMascotHidden = hidden
	s.preferences.ClaudeMascotHidden = hidden
	_ = s.persistPreferencePatch(func(p *byopPreferences) {
		p.ClaudeMascotHidden = hidden
	})
	s.invalidateUI()
}

// ─── Serif final-answer body ─────────────────────────────────────────────────

// ─── Classic / Studio home style ────────────────────────────────────────────

func (s *appState) setClaudeHomeStyle(style string) {
	style = strings.TrimSpace(strings.ToLower(style))
	if style != "classic" && style != "studio" {
		style = "classic"
	}
	if s.claudeHomeStyle == style {
		return
	}
	s.claudeHomeStyle = style
	s.preferences.ClaudeHomeStyle = style
	_ = s.persistPreferencePatch(func(p *byopPreferences) {
		p.ClaudeHomeStyle = style
	})
	// Switching into Studio must load the seven-day snapshot, not wait for the
	// next session refresh; the call is a cached no-op when it is already fresh.
	if style == "studio" {
		s.requestClaudeWorkspaceUsage()
	}
	s.invalidateUI()
}

func (s *appState) claudeHomeStyleResolved() string {
	if s.claudeHomeStyle == "studio" {
		return "studio"
	}
	return "classic"
}

// ─── Model picker order ─────────────────────────────────────────────────────

func (s *appState) setClaudeModelSort(mode string) {
	mode = normalizeClaudeModelSort(mode)
	if s.claudeModelSort == mode {
		return
	}
	s.claudeModelSort = mode
	s.preferences.ClaudeModelSort = mode
	_ = s.persistPreferencePatch(func(p *byopPreferences) {
		p.ClaudeModelSort = mode
	})
	s.invalidateUI()
}

func (s *appState) claudeModelSortResolved() string {
	return normalizeClaudeModelSort(s.claudeModelSort)
}

// ─── Contextual settings popover ────────────────────────────────────────────

// claudeSettingsButton opens a small popover with Claude-specific settings:
// process display mode and home style. The popover is built with MyGo's
// PopoverBase anchored to the button, so pressing outside it or pressing
// Escape closes it (review-e #3: the old PassThrough backdrop was inert).
func (s *appState) claudeSettingsButton(c *ui.Context, p palette) {
	label := text("claudeSettingsLabel")
	btn := ui.ButtonBase(c.Key("claude-settings-btn")).Label(label).
		Size(24, 24).Shrink(0).Radius(4).Center().Cursor(ui.CursorPointer).
		Background(ui.Color{})
	if btn.Hovered() || s.claudeSettingsOpen {
		btn = btn.Background(p.text.Alpha(.06))
	}
	btn.Children(func() {
		components.Icon(c, lu.Settings).Size(14, 14).TextColor(p.muted)
	})
	if btn.Clicked() {
		s.claudeSettingsOpen = !s.claudeSettingsOpen
		s.invalidateUI()
	}
	openBeforePopover := s.claudeSettingsOpen
	ui.PopoverBase(c, btn, &s.claudeSettingsOpen, func(panel ui.Element) {
		s.claudeSettingsPopover(c, p, panel, btn)
	})
	// PopoverBase clears the flag on Escape / outside press (not via our own
	// state path); repaint only on the open->closed transition so the panel
	// disappears, instead of on every frame the popover stays closed.
	if openBeforePopover && !s.claudeSettingsOpen {
		s.invalidateUI()
	}
}

// claudeSettingsPopover styles the anchored panel and builds its content: the
// process / home radios and the serif / mascot toggles, plus an accessible
// close button. The toggles are unchanged from before.
func (s *appState) claudeSettingsPopover(c *ui.Context, p palette, panel ui.Element, btn ui.Element) {
	panel.Column().Width(200).Padding(8).Gap(6).Margin(4, 0, 0, 0).
		Radius(8).Background(p.composerSurface).
		Border(0.5, p.borderStrong).Shadow(0, 4, 12, 0, p.shadowOverlay).
		AttachTo(btn, ui.AnchorBottomRight, ui.AnchorTopRight)
	panel.Children(func() {
		// Header: an explicit close control at the top-right.
		ui.Row(c).FillWidth().MinWidth(0).Children(func() {
			ui.Spacer(c).Grow(1)
			s.claudeCloseButton(c, p, "claude-settings-close", func() {
				s.claudeSettingsOpen = false
			})
		})
		components.Text(c, text("claudeProcessStyleLabel")).
			FontSize(fontCaption).FontWeight(600).TextColor(p.muted)
		// Flat
		flatActive := s.claudeProcessFlat
		s.claudeSettingRadio(c, p, "claude-proc-flat", text("claudeProcessFlat"), flatActive, func() {
			s.setClaudeProcessFlat(true)
		})
		// Column
		colActive := !s.claudeProcessFlat
		s.claudeSettingRadio(c, p, "claude-proc-col", text("claudeProcessColumn"), colActive, func() {
			s.setClaudeProcessFlat(false)
		})
		ui.Box(c).Height(1).FillWidth().Background(p.border)
		components.Text(c, text("claudeHomeStyleLabel")).
			FontSize(fontCaption).FontWeight(600).TextColor(p.muted)
		// Classic
		classicActive := s.claudeHomeStyleResolved() == "classic"
		s.claudeSettingRadio(c, p, "claude-home-classic", text("claudeHomeClassic"), classicActive, func() {
			s.setClaudeHomeStyle("classic")
		})
		// Studio
		studioActive := s.claudeHomeStyleResolved() == "studio"
		s.claudeSettingRadio(c, p, "claude-home-studio", text("claudeHomeStudio"), studioActive, func() {
			s.setClaudeHomeStyle("studio")
		})
		ui.Box(c).Height(1).FillWidth().Background(p.border)
		// Toggles: serif final-answer body, and the Pi mascot.
		s.claudeSettingToggle(c, p, "claude-serif-toggle", text("claudeSerifToggle"),
			s.claudeSerifBodyEnabled(), func(on bool) { s.setClaudeSerifBody(on) })
		s.claudeSettingToggle(c, p, "claude-mascot-toggle", text("claudeMascotToggle"),
			!s.claudeMascotHidden, func(on bool) { s.setClaudeMascotHidden(!on) })
		ui.Box(c).Height(1).FillWidth().Background(p.border)
		components.Text(c, text("claudeModelSortLabel")).
			FontSize(fontCaption).FontWeight(600).TextColor(p.muted)
		s.claudeSettingRadio(c, p, "claude-model-sort-catalog", text("claudeModelSortCatalog"),
			s.claudeModelSortResolved() == claudeModelSortCatalog, func() { s.setClaudeModelSort(claudeModelSortCatalog) })
		s.claudeSettingRadio(c, p, "claude-model-sort-model", text("claudeModelSortModel"),
			s.claudeModelSortResolved() == claudeModelSortModel, func() { s.setClaudeModelSort(claudeModelSortModel) })
		s.claudeSettingRadio(c, p, "claude-model-sort-brand", text("claudeModelSortBrand"),
			s.claudeModelSortResolved() == claudeModelSortBrand, func() { s.setClaudeModelSort(claudeModelSortBrand) })
	})
}

func (s *appState) claudeSettingRadio(c *ui.Context, p palette, key, label string, active bool, onPick func()) {
	btn := ui.ButtonBase(c.Key(key)).Label(label).
		FillWidth().MinWidth(0).Height(26).Padding(0, 6).Radius(4).
		Justify(ui.Start).AlignItems(ui.Center).Gap(6).
		Background(ui.Color{}).Cursor(ui.CursorPointer)
	if btn.Hovered() {
		btn = btn.Background(p.surfaceHover)
	}
	btn.Children(func() {
		dotColor := p.muted
		if active {
			dotColor = p.accent
		}
		ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(dotColor)
		components.Text(c, label).FontSize(fontSmall).TextColor(p.text)
	})
	if btn.Clicked() {
		onPick()
	}
}

// claudeSettingToggle draws a labelled on/off switch for a Claude setting. The
// switch itself is a rounded track with a knob; the whole row is the button.
func (s *appState) claudeSettingToggle(c *ui.Context, p palette, key, label string, on bool, onChange func(bool)) {
	btn := ui.ButtonBase(c.Key(key)).Label(label).
		FillWidth().MinWidth(0).Height(26).Padding(0, 6).Radius(4).
		Justify(ui.Start).AlignItems(ui.Center).Gap(6).
		Background(ui.Color{}).Cursor(ui.CursorPointer)
	if btn.Hovered() {
		btn = btn.Background(p.surfaceHover)
	}
	btn.Children(func() {
		components.Text(c, label).FontSize(fontSmall).TextColor(p.text).Grow(1).MinWidth(0)
		trackColor := p.border
		if on {
			trackColor = p.accent
		}
		track := ui.Box(c).Width(26).Height(14).Radius(7).Shrink(0).Background(trackColor)
		track.Children(func() {
			knob := ui.Box(c).Size(10, 10).Radius(5).Background(p.composerSurface)
			if on {
				knob = knob.AlignSelf(ui.End).Margin(2, 2, 2, 0)
			} else {
				knob = knob.AlignSelf(ui.Start).Margin(2, 0, 2, 2)
			}
		})
	})
	if btn.Clicked() {
		onChange(!on)
	}
}
