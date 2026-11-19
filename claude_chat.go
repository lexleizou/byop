package main

// Claude preset chat rendering: the user bubble, the final-answer Markdown
// view, and the waiting line that differentiate this preset from BoardUI
// and BYOP. The transcript structure and the assistant-turn layout are
// shared with the other presets through p29_view.go; only the pieces named
// below are preset-specific.

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/oneo-me/onevra/source/components"
)

// claudePalette is a thin alias kept for test compatibility; the authoritative
// palette is claudeThemePalette in claude_theme.go.
//
// Deprecated: use claudeThemePalette or themePaletteForAppearance directly.
func claudePalette(dark, high, reduceTransparency bool) palette {
	return claudeThemePalette(dark, high, reduceTransparency)
}

// claudeUserBubble renders the Claude right-aligned, low-contrast user
// bubble: no avatar, no header row, subtle background tint.
func (s *appState) claudeUserBubble(c *ui.Context, p palette, turnKey string, prompt *chatMessage) {
	windowWidth, _ := c.Size()
	colW := chatContentColumnWidth(p, s.chatMainWidth(windowWidth))
	// The bubble never exceeds the reading column, and its 240 floor is
	// clamped to it so a very narrow main area cannot push the bubble past the
	// edge; Clip keeps any over-wide content inside the rounded surface.
	bubbleMax := min(colW*0.75, 560)
	if bubbleMax > colW {
		bubbleMax = colW
	}
	if bubbleMax < min(240, colW) {
		bubbleMax = min(240, colW)
	}
	bubbleBg := p.text.Alpha(.04)
	if p.dark {
		bubbleBg = p.text.Alpha(.06)
	}
	ui.Column(c).Key(turnKey + "/user").Label(text("p29UserLabel")).
		FillWidth().MinWidth(0).Shrink(0).Gap(8).Children(func() {
		s.chatAttachmentChipRow(c, prompt.attachments, turnKey+"-attachments", ui.End)
		bubble := ui.Column(c).AlignSelf(ui.End).MaxWidth(bubbleMax).
			MinWidth(0).Shrink(1).
			Padding(10, 14).Radius(p.userBubbleRadius).
			Background(bubbleBg).Clip()
		bubble.Children(func() {
			components.Text(c, messageText(prompt)).
				FontSize(p.chatFont).LineHeight(p.chatLineHeight).
				TextColor(p.text).Selectable()
		})
	})
}

// claudeFinalAnswer is the preset-aware replacement of p29Final for the
// Claude palette: same layout, but the Markdown render is re-configured to
// use claudeLinkColor for hyperlinks.
func (s *appState) claudeFinalAnswer(
	c *ui.Context,
	p palette,
	tones p29Tones,
	turnKey string,
	state *p29TurnState,
	turn *p29Turn,
	reduced bool,
) {
	if turn.finalKind == p29FinalNone {
		return
	}
	answer := ui.Column(c).Key(turnKey + "/final").FillWidth().MinWidth(0).Gap(6)
	answer.Draw(func(_ *ui.Painter, r ui.Rect) {
		if r.H > 0 {
			state.answerH = r.H
		}
	})
	if state.seenLive && !reduced {
		reveal := ui.Animation{
			Duration: p29MotionAnswerReveal,
			Delay:    p29MotionRevealDelay,
			Ease:     p29EaseReveal(),
		}
		if !state.answerShown {
			state.answerShown = true
			state.answerPoseAt = c.Now()
			answer.AnimatePose(ui.Pose{Y: 4, Fade: 1}, ui.Animation{})
			c.After(p29MotionRevealDelay + p29MotionAnswerReveal + 40*1000000)
		} else if !state.revealDone {
			answer.AnimatePose(ui.Pose{}, reveal)
			if c.Now().Sub(state.answerPoseAt) >=
				p29MotionRevealDelay+p29MotionAnswerReveal {
				state.revealDone = true
			}
		}
	}
	answer.Children(func() {
		switch turn.finalKind {
		case p29FinalIncomplete:
			components.Text(c, text("p29IncompleteOutput")).FontSize(fontSmall).
				FontWeight(500).TextColor(tones.muted)
			s.claudeMarkdownView(c, p, turn.finalText)
		case p29FinalAnswer:
			s.claudeMarkdownView(c, p, turn.finalText)
		case p29FinalThinkingOnly:
			components.Text(c, text("p29ThinkingAsAnswerNote")).FontSize(fontSmall).
				TextColor(tones.muted)
			s.p29ThinkingCard(c, p, tones, state, turnKey+"/final-thinking",
				turn.finalText, true, reduced)
		case p29FinalNoText:
			components.Text(c, text("p29NoAnswerNote")).FontSize(fontSmall).
				TextColor(tones.muted)
		}
	})
}

// claudeMarkdownView renders Markdown with the Claude preset's link colour
// and configured theme.
func (s *appState) claudeMarkdownView(c *ui.Context, p palette, content string) {
	s.claudeConfigureMarkdown(c, p)
	markdown.View(c, content, &s.chatView.p29Markdown).FillWidth()
}

// claudeSerifBodyFontStack is Seat B's Markdown body font stack for the
// Claude preset. Seat A delivers the global claudeSerifFontFamily constant in
// claude_theme.go and wires it to preferences.ClaudeSerifBody; this
// B-specific name avoids a duplicate identifier at merge, and
// claudeConfigureMarkdown reads the same preference so the choice survives
// the merge.
const claudeSerifBodyFontStack = "Georgia, 'Times New Roman', 'Noto Serif SC', serif"

// claudeSerifBodyEnabled reports whether the final answer should render in
// the serif body stack. Nil keeps the serif default for a new or missing
// preference, and a plugin theme overlay still wins over it in
// claudeConfigureMarkdown.
func (s *appState) claudeSerifBodyEnabled() bool {
	return s.preferences.ClaudeSerifBody == nil || *s.preferences.ClaudeSerifBody
}

// claudeConfigureMarkdown applies the Claude link colour, table borders,
// serif typography and theme font override to the shared p29Markdown options.
func (s *appState) claudeConfigureMarkdown(c *ui.Context, p palette) {
	linkColor := claudeLinkColor(p)
	theme := markdown.DefaultTheme(c.Theme())
	theme.FontSize = p.chatFont
	theme.LineHeight = p.chatLineHeight
	theme.BlockSpacing = 12.0 / p.chatFont
	theme.ItemSpacing = 4.0 / p.chatFont
	theme.ListIndent = 22.0 / p.chatFont
	theme.Code = p.text
	theme.CodeBackground = p.text.Alpha(.09)
	theme.CodeSize = p.chatCodeFont / p.chatFont
	theme.CodeBlockBackground = p.raisedSurface
	theme.CodeBlockBorder = p.border
	theme.CodeBlockRadius = p.inputRadius
	theme.CodeBlockPadding = 12.0 / p.chatFont
	theme.CodeLineHeight = 1.4
	theme.Link = linkColor
	theme.TableBorder = p.border
	theme.TableHeader = p.text.Alpha(.04)
	// Font family: a plugin theme selection always wins (preserving the active
	// palette font), then the user's serif-body preference, then the app
	// default. Reading preferences.ClaudeSerifBody is what makes the choice
	// actually take effect on merge with Seat A's claude_theme.go.
	if bodyFont, codeFont := themeFontsForSelection(currentPluginThemeOverlay()); bodyFont != "" {
		theme.Font = bodyFont
		if codeFont != "" {
			theme.CodeFont = codeFont
		}
	} else if s.claudeSerifBodyEnabled() {
		theme.Font = claudeSerifBodyFontStack
	}
	s.chatView.p29Markdown.Theme = theme
}

// claudeWaitingLine renders the Claude waiting indicator: a subtle pulsing
// dot with "Thinking…" label when connected but producing nothing yet.
// Reduced motion drops the pulse.
func (s *appState) claudeWaitingLine(c *ui.Context, p palette, tones p29Tones, reduced bool) {
	label := text("claudeWaitingLabel")
	row := ui.Row(c).Key("claude-waiting").Label(label).
		FillWidth().MinWidth(0).Height(28).Gap(8).AlignItems(ui.Center)
	row.Children(func() {
		dotColor := p.accent
		if reduced {
			ui.Box(c).Size(6, 6).Radius(3).Shrink(0).
				Background(dotColor.Alpha(.7))
		} else {
			phase := float32(c.Now().UnixMilli()%1200) / 1200.0
			alpha := float32(0.3) + float32(0.5)*phase
			ui.Box(c).Size(6, 6).Radius(3).Shrink(0).
				Background(dotColor.Alpha(alpha))
			c.After(50 * 1000000) // 50ms; request next frame
		}
		components.Text(c, label).FontSize(fontSmall).
			LineHeight(1.4).TextColor(tones.meta)
	})
}
