package main

// P33 extended: Claude Style empty-conversation home views. Classic is a
// centered welcome with the composer below; Studio uses a left-aligned
// workspace title, recent-usage overview, and bottom composer. Both render
// only when s.chat is empty (a new or fresh session). The real usage data
// comes from s.hud.stats and the Pi session summaries.

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	lu "github.com/oneo-me/onevra/source/icons/lucide"
)

// claudeEmptyHome dispatches to Classic or Studio layout.
func (s *appState) claudeEmptyHome(c *ui.Context, p palette) {
	switch s.claudeHomeStyleResolved() {
	case "studio":
		s.claudeHomeStudio(c, p)
	default:
		s.claudeHomeClassic(c, p)
	}
}

// claudeHomeClassic renders a centered welcome message and hint; the
// composer below it is part of the normal floating layout, so only the
// transcript area is replaced here.
func (s *appState) claudeHomeClassic(c *ui.Context, p palette) {
	ui.Column(c).FillWidth().Padding(96, 0, 0, 0).AlignItems(ui.Center).Gap(12).Children(func() {
		components.Text(c, text("claudeHomeWelcome")).
			FontSize(p.titleFont).FontWeight(600).TextColor(p.text)
		components.Text(c, text("claudeHomeHint")).
			FontSize(p.bodyFont).TextColor(p.muted)
	})
}

// claudeHomeStudio renders a left-aligned workspace title, usage summary from
// real HUD data, and recent activity from the Pi sessions list.
func (s *appState) claudeHomeStudio(c *ui.Context, p palette) {
	// P33: schedule the seven-day workspace-usage snapshot on the first Studio
	// render (startup in Studio, a switch into it, or after a workspace reset), so
	// switching to Studio always triggers a load. Once a snapshot is cached this
	// is skipped in the frame; later reloads are driven by the session refresh.
	// The call does no I/O here; it launches the scan on its own goroutine.
	if s.claudeWorkspaceUsage == nil {
		s.requestClaudeWorkspaceUsage()
	}
	ui.Column(c).FillWidth().MinWidth(0).Padding(32, p.chatHorizontalPadding, 0, p.chatHorizontalPadding).Gap(16).Children(func() {
		// Workspace title
		wsName := s.piCwd
		if wsName == "" {
			wsName = text("claudeHomeWorkspaceDefault")
		}
		ui.Row(c).FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
			components.Icon(c, lu.FolderOpen).Size(14, 14).TextColor(p.muted).Shrink(0)
			components.Text(c, wsName).FontSize(p.titleFont).FontWeight(600).
				TextColor(p.text).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
		})
		// Usage overview from real HUD/session data.
		ui.Row(c).FillWidth().MinWidth(0).Gap(16).Children(func() {
			s.claudeWorkspaceActivityCard(c, p)
			s.claudeUsageCard(c, p)
		})
		// P33: the last seven days of real workspace activity, read from the
		// immutable snapshot built in the background session reload.
		s.claudeWorkspaceSevenDayCard(c, p)
		// Recent sessions summary (real Pi session data).
		s.claudeRecentSessions(c, p)
	})
}

// claudeWorkspaceActivity reports the real activity of the current workspace
// from the loaded Pi session summaries: how many conversations it holds and
// on how many distinct calendar days work happened. s.piSessions is already
// scoped to the current workspace (piSessionsForWorkspace), so these numbers
// describe this workspace even on an empty new session where the HUD has no
// usage yet.
func (s *appState) claudeWorkspaceActivity() (sessions int, activeDays int) {
	sessions = len(s.piSessions)
	days := make(map[string]struct{}, sessions)
	for _, sess := range s.piSessions {
		for _, t := range []time.Time{sess.Created, sess.Updated} {
			if t.IsZero() {
				continue
			}
			y, m, d := t.Local().Date()
			days[fmt.Sprintf("%04d-%02d-%02d", y, int(m), d)] = struct{}{}
		}
	}
	return sessions, len(days)
}

// claudeWorkspaceActivityCard shows the workspace's real conversation count
// and active-day count, computed from the session summaries. It is meaningful
// on an empty new session, where the HUD usage card has nothing to show.
func (s *appState) claudeWorkspaceActivityCard(c *ui.Context, p palette) {
	sessions, activeDays := s.claudeWorkspaceActivity()
	ui.Column(c).Grow(1).MinWidth(0).Padding(12).Gap(6).
		Radius(8).Background(p.raisedSurface).Border(0.5, p.border).Children(func() {
		components.Text(c, text("claudeWorkspaceActivityTitle")).
			FontSize(fontCaption).FontWeight(600).TextColor(p.muted)
		s.claudeUsageRow(c, p, text("claudeWorkspaceSessions"),
			textArgs("claudeCountConversations", map[string]any{"count": sessions}))
		s.claudeUsageRow(c, p, text("claudeWorkspaceActiveDays"),
			textArgs("claudeCountActiveDays", map[string]any{"count": activeDays}))
	})
}

// claudeUsageCard shows today's activity stats from the HUD. If there is no
// data yet, the values are marked as unknown.
func (s *appState) claudeUsageCard(c *ui.Context, p palette) {
	ui.Column(c).Grow(1).MinWidth(0).Padding(12).Gap(6).
		Radius(8).Background(p.raisedSurface).Border(0.5, p.border).Children(func() {
		components.Text(c, text("claudeUsageTitle")).
			FontSize(fontCaption).FontWeight(600).TextColor(p.muted)
		stats := s.hud.stats
		if stats == nil || (stats.Tokens.Input == 0 && stats.Tokens.Output == 0) {
			components.Text(c, text("claudeUsageUnknown")).
				FontSize(fontSmall).TextColor(p.muted)
			return
		}
		// Input / output tokens
		s.claudeUsageRow(c, p, text("claudeUsageInput"), formatPiTokens(stats.Tokens.Input))
		s.claudeUsageRow(c, p, text("claudeUsageOutput"), formatPiTokens(stats.Tokens.Output))
		// Cache
		if stats.Tokens.CacheRead > 0 || stats.Tokens.CacheWrite > 0 {
			cacheStr := fmt.Sprintf("%s / %s",
				formatPiTokens(stats.Tokens.CacheRead),
				formatPiTokens(stats.Tokens.CacheWrite))
			s.claudeUsageRow(c, p, text("claudeUsageCache"), cacheStr)
		}
		// Cost from session if available
		if stats.Cost > 0 {
			s.claudeUsageRow(c, p, text("claudeUsageCost"), fmt.Sprintf("$%.4f", stats.Cost))
		}
		// Context
		if ctx := s.piHUDContextLabel(); ctx != "" {
			s.claudeUsageRow(c, p, text("claudeUsageContext"), ctx)
		}
	})
}

func (s *appState) claudeUsageRow(c *ui.Context, p palette, label, value string) {
	ui.Row(c).FillWidth().MinWidth(0).Gap(4).Children(func() {
		components.Text(c, label).FontSize(fontSmall).TextColor(p.muted).Shrink(0)
		ui.Spacer(c).Grow(1)
		components.Text(c, value).FontSize(fontSmall).FontFeatures("tnum").
			TextColor(p.text)
	})
}

// claudeRecentSessions shows the last few Pi session summaries with their
// real timestamps and names, to extent possible.
func (s *appState) claudeRecentSessions(c *ui.Context, p palette) {
	if len(s.piSessions) == 0 {
		return
	}
	limit := 5
	sessions := s.piSessions
	if len(sessions) > limit {
		sessions = sessions[:limit]
	}
	ui.Column(c).FillWidth().MinWidth(0).Gap(4).Children(func() {
		components.Text(c, text("claudeRecentTitle")).
			FontSize(fontCaption).FontWeight(600).TextColor(p.muted)
		for _, sess := range sessions {
			title := firstNonEmpty(sess.Title, sess.Name, sess.ID)
			if title == "" {
				title = text("claudeHomeSessionUnknown")
			}
			ts := ""
			if !sess.Updated.IsZero() {
				ts = claudeFormatRelativeTime(sess.Updated)
			}
			row := ui.Row(c).FillWidth().MinWidth(0).Height(26).Gap(8).
				AlignItems(ui.Center).Padding(0, 4).Radius(4)
			if row.Hovered() {
				row.Background(p.surfaceHover)
			}
			row.Children(func() {
				components.Text(c, title).FontSize(fontSmall).TextColor(p.text).
					SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
				if ts != "" {
					components.Text(c, ts).FontSize(fontCaption).TextColor(p.muted).Shrink(0)
				}
			})
			summary := sess
			if row.Clicked() {
				s.switchPiSession(summary)
			}
		}
	})
}

// claudeWorkspaceSevenDayCard renders the last seven days of real workspace
// activity from the immutable snapshot: a simple strip of per-day conversation
// counts, and the window totals (active days, rounds, and input / output /
// cache tokens with USD cost where Pi recorded one). It performs no I/O and
// mutates nothing; with no snapshot yet (or no activity) it shows the honest
// empty state rather than inventing numbers.
func (s *appState) claudeWorkspaceSevenDayCard(c *ui.Context, p palette) {
	usage := s.claudeWorkspaceUsage
	ui.Column(c).FillWidth().MinWidth(0).Padding(12).Gap(8).
		Radius(8).Background(p.raisedSurface).Border(0.5, p.border).Children(func() {
		components.Text(c, text("claudeWorkspaceSevenDayTitle")).
			FontSize(fontCaption).FontWeight(600).TextColor(p.muted)
		if usage == nil || !usage.HasActivity {
			components.Text(c, text("claudeWorkspaceSevenDayEmpty")).
				FontSize(fontSmall).TextColor(p.muted)
			return
		}
		maxRounds := 1
		for i := range usage.Days {
			if usage.Days[i].Rounds > maxRounds {
				maxRounds = usage.Days[i].Rounds
			}
		}
		// Seven-day activity strip: one bar per day, height scaled to that day's
		// round count, labelled with the weekday and the count.
		ui.Row(c).FillWidth().MinWidth(0).Gap(4).AlignItems(ui.End).Children(func() {
			for i := range usage.Days {
				day := usage.Days[i]
				height := float32(4)
				if day.Rounds > 0 {
					height = 4 + float32(day.Rounds)*28/float32(maxRounds)
				}
				barColor := p.muted.Alpha(.25)
				if day.Rounds > 0 {
					barColor = p.accent
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Width(14).Height(height).Radius(2).Background(barColor)
					countLabel := "·"
					if day.Rounds > 0 {
						countLabel = fmt.Sprintf("%d", day.Rounds)
					}
					components.Text(c, countLabel).FontSize(fontCaption).
						FontFeatures("tnum").TextColor(p.text)
					components.Text(c, claudeLocalizedWeekday(day.Date)).
						FontSize(fontCaption).TextColor(p.muted)
				})
			}
		})
		// Window totals from the real records.
		s.claudeUsageRow(c, p, text("claudeWorkspaceSevenDayRounds"),
			textArgs("claudeCountRounds", map[string]any{"count": usage.Rounds}))
		s.claudeUsageRow(c, p, text("claudeWorkspaceActiveDays"),
			textArgs("claudeCountActiveDays", map[string]any{"count": usage.ActiveDays}))
		if usage.Input > 0 || usage.Output > 0 {
			s.claudeUsageRow(c, p, text("claudeUsageInput"), formatPiTokens(usage.Input))
			s.claudeUsageRow(c, p, text("claudeUsageOutput"), formatPiTokens(usage.Output))
		}
		if usage.CacheRead > 0 || usage.CacheWrite > 0 {
			cacheStr := fmt.Sprintf("%s / %s",
				formatPiTokens(usage.CacheRead), formatPiTokens(usage.CacheWrite))
			s.claudeUsageRow(c, p, text("claudeUsageCache"), cacheStr)
		}
		// USD only where Pi recorded a cost; never a price guess.
		if usage.CostKnown {
			s.claudeUsageRow(c, p, text("claudeUsageCost"), fmt.Sprintf("$%.4f", usage.Cost))
		} else {
			s.claudeUsageRow(c, p, text("claudeUsageCost"), text("claudeUsageCostUnknown"))
		}
	})
}

// claudeLocalizedWeekday returns the abbreviated weekday name for t in the
// language the app is showing, falling back to the English short form when the
// locale has no names loaded.
func claudeLocalizedWeekday(t time.Time) string {
	if names := i18n.Weekdays(i18n.Locale(), i18n.Abbreviated, true); int(t.Weekday()) < len(names) {
		if name := names[int(t.Weekday())]; name != "" {
			return name
		}
	}
	return t.Format("Mon")
}

// claudeFormatRelativeTime returns a human-friendly relative time string.
func claudeFormatRelativeTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return text("claudeTimeJustNow")
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		days := int(d.Hours()) / 24
		return fmt.Sprintf("%dd", days)
	}
}
