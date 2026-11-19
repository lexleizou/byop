package main

// Claude preset context bar: the bottom stats row shown under the composer.
// The design requires real values from the HUD: input/output tokens, cache,
// speed, context capacity, turn/step count. Clicking the context item opens
// the existing stats detail or, when available, the compaction action. B
// owns this presentation; A provides the palette, link colour and preset
// constant.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	lu "github.com/oneo-me/onevra/source/icons/lucide"
)

// claudeStatsRow renders the compact stats line that the Claude preset shows
// directly below the composer. Only fields the HUD actually has are shown;
// unknown values are omitted rather than guessed. It returns the row element so
// the stats popover can anchor to it (review-e #3: proper outside/Escape
// dismissal); an empty Element when there is nothing to show.
func (s *appState) claudeStatsRow(c *ui.Context, p palette) ui.Element {
	items := s.claudeStatsItems()
	if len(items) == 0 {
		return ui.Element{}
	}
	parts := make([]string, 0, len(items))
	for _, it := range items {
		parts = append(parts, it.text)
	}
	label := strings.Join(parts, "  ·  ")
	row := ui.Row(c).Key("claude-stats-row").Label(label).
		FillWidth().MinWidth(0).Height(22).Gap(12).AlignItems(ui.Center).
		// Align the stats row with the composer's typed text (review-e: the
		// card uses its own inset, not chatHorizontalPadding, so this row was
		// visibly offset from the input it describes).
		Padding(0, composerTextInset(p)).
		Tooltip(s.piHUDTooltip())
	row.Children(func() {
		for i, it := range items {
			color := p.muted
			// Highlight the context capacity when it is at a warning level.
			switch it.warn {
			case 2:
				color = p.danger
			case 1:
				color = p.warning
			}
			node := components.Text(c, it.text).FontSize(fontSmall).
				LineHeight(1.2).FontFeatures("tnum").
				TextColor(color)
			if i == 0 {
				node = node.Shrink(1).MinWidth(0).Ellipsis("…")
			} else {
				node = node.Shrink(0)
			}
			_ = node
		}
	})
	// The context chip is click-reachable: it opens the same popover the
	// composer chip uses, or the compact action when available.
	if row.Clicked() {
		s.openClaudeContextDetail(c)
	}
	return row
}

// claudeStat is one bottom-stats entry: its localized display text and the
// context-capacity warning level (0 none, 1 warn, 2 danger). Every label goes
// through the locale catalog (finding #11); the row styles the context entry
// from `warn`, which replaces the old "ctx " English-prefix test.
type claudeStat struct {
	text string
	warn int
}

// claudeStatsItems composes the visible stat entries from HUD data. Each
// label is localized; unknown items are skipped and nothing is fabricated.
func (s *appState) claudeStatsItems() []claudeStat {
	items := make([]claudeStat, 0, 8)
	// Elapsed time for the current or last session.
	if elapsed := s.claudeElapsedLabel(); elapsed != "" {
		items = append(items, claudeStat{
			text: textArgs("claudeStatElapsed", map[string]any{"duration": elapsed}),
		})
	}
	stats := s.hud.stats
	if stats != nil {
		if stats.Tokens.Input > 0 {
			items = append(items, claudeStat{
				text: textArgs("claudeStatInput", map[string]any{"tokens": formatPiTokens(stats.Tokens.Input)}),
			})
		}
		if stats.Tokens.Output > 0 {
			items = append(items, claudeStat{
				text: textArgs("claudeStatOutput", map[string]any{"tokens": formatPiTokens(stats.Tokens.Output)}),
			})
		}
		if stats.Tokens.CacheRead > 0 || stats.Tokens.CacheWrite > 0 {
			items = append(items, claudeStat{
				text: textArgs("claudeStatCache", map[string]any{
					"read":  formatPiTokens(stats.Tokens.CacheRead),
					"write": formatPiTokens(stats.Tokens.CacheWrite),
				}),
			})
		}
		if stats.Cost > 0 {
			// A bare currency amount is locale-neutral; leave it numeric.
			items = append(items, claudeStat{text: fmt.Sprintf("$%.3f", stats.Cost)})
		}
	}
	if rate, ok := s.piHUDCurrentTPS(); ok && rate > 0 {
		items = append(items, claudeStat{
			text: textArgs("claudeStatSpeed", map[string]any{"rate": fmt.Sprintf("%.1f", rate)}),
		})
	}
	if context := s.piHUDContextLabel(); context != "" {
		warn := 0
		if percent, ok := piContextPercent(s.hud.stats); ok {
			warn = hudContextSeverity(percent, ok)
		}
		items = append(items, claudeStat{
			// piHUDContextLabel already carries the "Context" caption, so show it
			// directly; wrapping it in claudeStatContext would double the prefix.
			text: context,
			warn: warn,
		})
	}
	// Turn and step counts, from the in-memory chat slice.
	turns := countClaudeTurns(s.chat)
	steps := countClaudeSteps(s.chat)
	if turns > 0 {
		items = append(items, claudeStat{
			text: textArgs("claudeStatTurns", map[string]any{"count": turns}),
		})
		if steps > 0 {
			items = append(items, claudeStat{
				text: textArgs("claudeStatSteps", map[string]any{"count": steps}),
			})
		}
	}
	return items
}

// claudeStatsLabel joins the current stat entries into one localized string.
// Tests resolve it through the catalog so the row's content is checked in the
// active language without hard-coding English.
func (s *appState) claudeStatsLabel() string {
	items := s.claudeStatsItems()
	parts := make([]string, 0, len(items))
	for _, it := range items {
		parts = append(parts, it.text)
	}
	return strings.Join(parts, "  ·  ")
}

// claudeElapsedLabel returns the plain session duration ("5s", "1m20s") from
// the transcript timings, or "" when it cannot be known. The surrounding
// "elapsed" word is added by the localized claudeStatElapsed key.
func (s *appState) claudeElapsedLabel() string {
	if s.hud.stats == nil {
		return ""
	}
	// Use stream timing if available.
	if !s.hud.streamStartedAt.IsZero() && s.runActive() {
		d := time.Since(s.hud.streamStartedAt)
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	// If there are assistant messages with endedAt, compute total duration.
	var first, last time.Time
	for i := range s.chat {
		if s.chat[i].role == chatAssistant && !s.chat[i].startedAt.IsZero() {
			if first.IsZero() {
				first = s.chat[i].startedAt
			}
		}
		if s.chat[i].role == chatAssistant && !s.chat[i].endedAt.IsZero() {
			last = s.chat[i].endedAt
		}
	}
	if first.IsZero() || last.IsZero() {
		return ""
	}
	d := last.Sub(first)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
}

// countClaudeTurns counts user messages, one per turn.
func countClaudeTurns(messages []chatMessage) int {
	n := 0
	for _, m := range messages {
		if m.role == chatUser {
			n++
		}
	}
	return n
}

// countClaudeSteps counts the model actions in the transcript — the tool
// calls only (finding #11: an answer's prose blocks are not steps, so the
// count means what it says). Text and other blocks are not counted.
func countClaudeSteps(messages []chatMessage) int {
	n := 0
	for _, m := range messages {
		if m.role != chatAssistant {
			continue
		}
		for _, b := range m.blocks {
			if b.kind == chatBlockTool {
				n++
			}
		}
	}
	return n
}

// openClaudeContextDetail triggers the in-place stats detail popover.
// When the host has a compaction action available, it is offered inside
// the popover rather than triggered directly.
func (s *appState) openClaudeContextDetail(c *ui.Context) {
	s.claudeStatsPopoverOpen = true
	s.invalidateUI()
	_ = c
}

// triggerClaudeCompact issues an explicit Compact request against the current
// Pi session (finding #6: compaction is only ever a user action, never an
// implicit one, and carries a session/epoch guard). The RPC flows through the
// normal compaction event handlers, so s.compacting is set by the host's
// compaction_start event. The call is guarded by compactActionAvailable so a
// second click cannot double-send.
func (s *appState) triggerClaudeCompact() {
	if !s.compactActionAvailable() {
		return
	}
	client := s.pi
	clientEpoch := s.piEpoch
	clientSession := s.piSessionKey()
	// Optimistically mark the turn compacting so the button cannot be pressed
	// again before the host echoes compaction_start; the real flag is owned by
	// the event handler, and a stale guard is cleared if the send fails.
	s.compacting = true
	s.invalidateUI()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := client.Compact(ctx, "")
		s.postUI(func() {
			// Session/epoch guard: a late failure on a swapped-out session must
			// not clear a newer compaction's in-flight flag or surface a stale
			// error. s.compacting is otherwise reset by the compaction events.
			if s.pi != client || s.piEpoch != clientEpoch || s.piSessionKey() != clientSession {
				return
			}
			if err != nil {
				s.compacting = false
				s.piError = uiErrorText(err, text("errorPiCompactFailed"))
				s.showNotice(text("noticeClaudeCompactFailed"))
				s.invalidateUI()
				return
			}
			// The send succeeded: the host's compaction_start/end events now own
			// s.compacting and the HUD refresh. Re-open the popover detail so the
			// user sees the updated figures when they land.
			s.invalidateUI()
		})
	}()
}

// claudeContextChip renders the compact context capacity pill in the
// composer accessory row for the Claude preset. The chip shows the used
// percentage as a bar and text; clicking it opens stats or triggers the
// host compaction when available.
func (s *appState) claudeContextChip(c *ui.Context, p palette) {
	context := s.piHUDContextLabel()
	if context == "" {
		return
	}
	percent, ok := piContextPercent(s.hud.stats)
	severity := 0
	if ok {
		severity = hudContextSeverity(percent, ok)
	}
	color := p.muted
	switch severity {
	case 2:
		color = p.danger
	case 1:
		color = p.warning
	}
	// piHUDContextLabel already includes the context caption, so render it
	// directly rather than wrapping it in claudeStatContext (double prefix).
	label := context
	button := ui.ButtonBase(c.Key("claude-context-chip")).Label(label).
		Tooltip(text("claudeContextChipTooltip")).
		Height(20).Padding(0, 6).Radius(4).Shrink(0).Gap(4).
		Background(p.text.Alpha(.04)).Cursor(ui.CursorPointer)
	if button.Hovered() || button.Focused() {
		button.Background(p.text.Alpha(.08))
	}
	button.Children(func() {
		components.Icon(c, lu.Gauge).Size(12, 12).Shrink(0).TextColor(color)
		components.Text(c, label).FontSize(fontSmall).LineHeight(1).
			FontFeatures("tnum").TextColor(color)
	})
	if button.Clicked() {
		s.openClaudeContextDetail(c)
	}
}

// compactActionAvailable reports whether the host can compact the current
// session: connected, idle, and the auto-compact setting reports capacity
// pressure or the user has triggered it. This mirrors what the composer's
// own compact control checks.
// compactActionAvailable reports whether the Claude stats popover may offer a
// manual compaction (finding #6): the host is connected and the session is
// idle and not already compacting. It deliberately does not consult
// s.hud.autoCompact — auto-compaction is a background setting, not the
// user's manual action, and using it here meant the stats row compacted a
// session on an accidental click whenever the setting happened to be on.
func (s *appState) compactActionAvailable() bool {
	if s.pi == nil || s.piConn != piConnected {
		return false
	}
	if s.runActive() || s.compacting {
		return false
	}
	return countClaudeTurns(s.chat) > 0
}

// claudeStatsPopover renders the in-place detail overlay showing cache,
// cost, context usage, and a compact button when available. It is anchored to
// the stats row and built with MyGo's PopoverBase, so clicking outside the
// panel or pressing Escape dismisses it (review-e #3: the old PassThrough
// backdrop was removed from hit-testing and never fired). An explicit, labelled
// close button is offered for assistive technology.
func (s *appState) claudeStatsPopover(c *ui.Context, p palette, anchor ui.Element) {
	if !s.claudeStatsPopoverOpen {
		return
	}
	ui.PopoverBase(c, anchor, &s.claudeStatsPopoverOpen, func(panel ui.Element) {
		// Place the detail above the stats row it describes, right where the old
		// Bottom(40).Left(...) inset sat.
		panel.Column().Width(260).Padding(12).Gap(8).Margin(4, 0, 0, 0).
			Radius(8).Background(p.composerSurface).
			Border(0.5, p.borderStrong).Shadow(0, 4, 16, 0, p.shadowOverlay).
			AttachTo(anchor, ui.AnchorTopLeft, ui.AnchorBottomLeft)
		panel.Children(func() {
			ui.Row(c).FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
				components.Text(c, text("claudeStatsDetailTitle")).
					FontSize(fontCaption).FontWeight(600).TextColor(p.muted).Grow(1).MinWidth(0)
				s.claudeCloseButton(c, p, "claude-stats-close", func() {
					s.claudeStatsPopoverOpen = false
				})
			})
			stats := s.hud.stats
			if stats != nil {
				s.claudePopStatRow(c, p, text("claudeUsageInput"), formatPiTokens(stats.Tokens.Input))
				s.claudePopStatRow(c, p, text("claudeUsageOutput"), formatPiTokens(stats.Tokens.Output))
				if stats.Tokens.CacheRead > 0 || stats.Tokens.CacheWrite > 0 {
					cacheStr := fmt.Sprintf("%s / %s",
						formatPiTokens(stats.Tokens.CacheRead),
						formatPiTokens(stats.Tokens.CacheWrite))
					s.claudePopStatRow(c, p, text("claudeUsageCache"), cacheStr)
				}
				if stats.Cost > 0 {
					s.claudePopStatRow(c, p, text("claudeUsageCost"), fmt.Sprintf("$%.4f", stats.Cost))
				}
				if ctx := s.piHUDContextLabel(); ctx != "" {
					s.claudePopStatRow(c, p, text("claudeUsageContext"), ctx)
				}
			} else {
				components.Text(c, text("claudeUsageUnknown")).
					FontSize(fontSmall).TextColor(p.muted)
			}
			// Compact button
			if s.compactActionAvailable() {
				ui.Box(c).Height(1).FillWidth().Background(p.border)
				compactLabel := text("claudeCompactButton")
				btn := ui.ButtonBase(c.Key("claude-compact-btn")).Label(compactLabel).
					FillWidth().MinWidth(0).Height(28).Padding(0, 8).Radius(6).
					Justify(ui.Center).AlignItems(ui.Center).Gap(4).
					Background(p.accent.Alpha(.12)).TextColor(p.accentText).
					Cursor(ui.CursorPointer)
				if btn.Hovered() {
					btn = btn.Background(p.accent.Alpha(.20))
				}
				btn.Children(func() {
					components.Icon(c, lu.Languages).Size(12, 12).Shrink(0)
					components.Text(c, compactLabel).FontSize(fontSmall).
						FontWeight(500).TextColor(p.accentText)
				})
				if btn.Clicked() {
					s.claudeStatsPopoverOpen = false
					s.triggerClaudeCompact()
				}
			}
			components.Text(c, text("claudeStatsCloseHint")).
				FontSize(fontCaption).TextColor(p.muted)
		})
	})
	// PopoverBase clears the open flag on Escape / outside press; that happens
	// inside the overlay rather than through our own state path, so repaint to
	// drop the panel.
	if !s.claudeStatsPopoverOpen {
		s.invalidateUI()
	}
}

// claudeCloseButton draws a small, labelled (accessible) X button that closes
// a Claude popover via onClose. The label is the shared "Close" string so the
// control is announced and can be reached/activated by assistive technology.
func (s *appState) claudeCloseButton(c *ui.Context, p palette, key string, onClose func()) {
	closeLabel := text("workspaceChangesClose")
	btn := ui.ButtonBase(c.Key(key)).Label(closeLabel).
		Size(20, 20).Shrink(0).Radius(4).Center().Cursor(ui.CursorPointer).
		Background(ui.Color{})
	if btn.Hovered() || btn.Focused() {
		btn = btn.Background(p.text.Alpha(.08))
	}
	btn.Children(func() {
		components.Icon(c, lu.X).Size(12, 12).TextColor(p.muted)
	})
	if btn.Clicked() {
		onClose()
	}
}

func (s *appState) claudePopStatRow(c *ui.Context, p palette, label, value string) {
	ui.Row(c).FillWidth().MinWidth(0).Gap(4).Children(func() {
		components.Text(c, label).FontSize(fontSmall).TextColor(p.muted).Shrink(0)
		ui.Spacer(c).Grow(1)
		components.Text(c, value).FontSize(fontSmall).FontFeatures("tnum").
			TextColor(p.text)
	})
}
