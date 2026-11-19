package main

// P33 extended: Claude trajectory view. Shows the current session's turns
// as a per-turn list of tool calls, status, and summary. The user can
// switch back to Chat view to continue typing. This uses the same s.chat
// data as p29Transcript but presents it as a structured trajectory instead
// of a conversation flow.

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	lu "github.com/oneo-me/onevra/source/icons/lucide"
)

// claudeTrajectoryView renders the turn-by-turn trajectory of the current
// conversation: each turn shows the user prompt, then the assistant's tool
// calls, their status, and any final text as a compact summary. Turn
// grouping reuses p29NextTurn so a non user/assistant record can never hang
// the loop (finding #14: reuse the existing P29 grouping).
func (s *appState) claudeTrajectoryView(c *ui.Context) {
	p := s.p29Palette(c)
	tones := p29TonesFor(p)
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).MinWidth(0).Children(func() {
		viewport := components.ScrollView(c, components.ScrollViewOptions{}).
			Key("trajectory").FillWidth().Grow(1).MinHeight(0).MinWidth(0)
		viewport.Children(func() {
			ui.Column(c).FillWidth().MinWidth(0).Padding(16, p.chatHorizontalPadding, 16, p.chatHorizontalPadding).
				Gap(2).Children(func() {
				turnNo := 0
				for i := 0; i < len(s.chat); {
					var start int
					var prompt *chatMessage
					var assistants []*chatMessage
					i, start, prompt, assistants = p29NextTurn(s.chat, i)
					// A turn may hold many records (several assistant blocks,
					// tool calls), so the message index cannot imply the turn
					// number (review-e: index/2+1 skipped numbers). Count turns
					// directly.
					turnNo++
					s.claudeTrajectoryTurn(c, p, tones, start, turnNo, prompt, assistants)
				}
			})
		})
	})
}

// claudeEllipsis truncates on rune boundaries (never splitting a multi-byte
// character) and appends a single ellipsis when it cut text.
func claudeEllipsis(value string, maximum int) string {
	runes := []rune(value)
	if len(runes) <= maximum {
		return value
	}
	return string(runes[:maximum]) + "…"
}

// claudeTrajectoryTurn renders one turn as a trajectory row.
func (s *appState) claudeTrajectoryTurn(
	c *ui.Context,
	p palette,
	tones p29Tones,
	index int,
	turnNo int,
	prompt *chatMessage,
	assistants []*chatMessage,
) {
	turnKey := fmt.Sprintf("traj-%d", index)
	ui.Column(c).Key(turnKey).FillWidth().MinWidth(0).Shrink(0).Gap(4).
		Padding(6, 0).BorderWidth(0, 0, 0.5, 0).BorderColor(p.border).Children(func() {
		// Turn header: turn number + prompt text (truncated on a rune edge)
		ui.Row(c).FillWidth().MinWidth(0).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
			turnNum := fmt.Sprintf("%d", turnNo)
			components.Text(c, "#"+turnNum).FontSize(fontSmall).FontWeight(600).
				TextColor(p.accentText).Shrink(0)
			if prompt != nil {
				promptText := claudeEllipsis(messageText(prompt), 60)
				components.Text(c, promptText).FontSize(fontSmall).TextColor(p.text).
					SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
			}
		})
		// Assistant tool calls
		for _, a := range assistants {
			for _, b := range a.blocks {
				if b.kind == chatBlockTool {
					s.claudeTrajectoryTool(c, p, tones, b)
				}
			}
			// Final text block summary
			for _, b := range a.blocks {
				if b.kind == chatBlockText && b.text != "" {
					summary := claudeEllipsis(b.text, 80)
					ui.Row(c).FillWidth().MinWidth(0).Shrink(0).Padding(2, 0, 2, 16).Children(func() {
						components.Text(c, summary).FontSize(fontCaption).
							TextColor(tones.muted).SingleLine().Ellipsis("…").
							MinWidth(0).Shrink(1)
					})
					break
				}
			}
		}
	})
}

func (s *appState) claudeTrajectoryTool(c *ui.Context, p palette, tones p29Tones, block chatBlock) {
	statusIcon := lu.CircleCheck
	statusColor := p.success
	switch block.tool.status {
	case toolCallRunning:
		statusIcon = lu.Loader
		statusColor = p.warning
	case toolCallFailed:
		statusIcon = lu.CircleX
		statusColor = p.danger
	}
	name := block.tool.name
	if name == "" {
		name = text("claudeTrajectoryToolUnknown")
	}
	ui.Row(c).FillWidth().MinWidth(0).Shrink(0).Padding(1, 0, 1, 16).Gap(6).
		AlignItems(ui.Center).Children(func() {
		components.Icon(c, statusIcon).Size(11, 11).Shrink(0).TextColor(statusColor)
		components.Text(c, name).FontSize(fontCaption).TextColor(p.text).
			SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
	})
}
