package main

// Claude preset mascot: an original Pi pixel character drawn on the
// composer's top edge. States: idle, thinking, tool, output, waiting,
// failed, done. Click feedback: a brief opacity change. Reduced motion:
// static. Do not copy Clawd or any proprietary character.

import (
	"github.com/egoist/mygo/ui"
)

// mascotState captures what the Pi pixel character should display.
type mascotState uint8

const (
	mascotIdle mascotState = iota
	mascotThinking
	mascotTool
	mascotOutput
	mascotWaiting
	mascotFailed
	mascotDone
)

// mascotStateFor derives the visual state from the conversation runtime.
func (s *appState) mascotStateFor() mascotState {
	if s.piConnectionErrorActive() || s.piError != "" {
		return mascotFailed
	}
	if !s.runActive() {
		if s.isMascotDone() {
			return mascotDone
		}
		return mascotIdle
	}
	// Live: waiting for first output?
	if len(s.chat) == 0 {
		return mascotWaiting
	}
	last := s.chat[len(s.chat)-1]
	if last.role == chatUser {
		return mascotWaiting
	}
	current := s.currentAssistant()
	if current == nil {
		return mascotWaiting
	}
	if current.status == text("assistantWaiting") {
		return mascotWaiting
	}
	// Check for running tool blocks.
	for i := len(s.chat) - 1; i >= 0; i-- {
		msg := &s.chat[i]
		if msg.role != chatAssistant {
			break
		}
		for _, b := range msg.blocks {
			if b.kind == chatBlockTool && b.tool.status == toolCallRunning {
				return mascotTool
			}
		}
	}
	// Thinking streaming.
	if current.thinking != "" && len(current.blocks) == 0 {
		return mascotThinking
	}
	// Output streaming.
	for _, b := range current.blocks {
		if b.kind == chatBlockText && b.text != "" {
			return mascotOutput
		}
	}
	return mascotThinking
}

// isMascotDone reports whether the last assistant message completed normally.
func (s *appState) isMascotDone() bool {
	if s.runActive() {
		return false
	}
	if len(s.chat) == 0 {
		return false
	}
	last := s.chat[len(s.chat)-1]
	if last.role != chatAssistant {
		return false
	}
	return !last.endedAt.IsZero() && last.status == ""
}

// claudeMascot draws the Pi pixel character on the composer card's top border.
// The mascot is 18x18 DIP, attached to the top-right of the card (not the whole
// composer column, which has menus above it — that made the sprite float ~40px
// above the input in the preview). It is built in an Overlay so the attach can
// read the card's laid-out box.
func (s *appState) claudeMascot(c *ui.Context, p palette, reduced bool, card ui.Element) {
	if s.claudeMascotHidden {
		return
	}
	state := s.mascotStateFor()
	label := text("claudeMascotLabel")

	ui.Overlay(c, func() {
		box := ui.Box(c).Key("claude-mascot").Label(label).
			AttachTo(card, ui.AnchorTopRight, ui.AnchorTopRight).Top(-9).Right(16).
			Size(18, 18).Radius(4).Background(p.surface).
			Border(0.5, p.border).Cursor(ui.CursorPointer)

		if box.Hovered() {
			box.Background(p.surfaceHover)
		}
		clicked := box.Clicked()
		if clicked {
			box.Opacity(.7)
		}

		// Animation frame: cycle while a live state is active.
		frame := 0
		if !reduced && (state == mascotThinking || state == mascotTool ||
			state == mascotOutput || state == mascotWaiting) {
			frame = int(c.Now().UnixMilli()/400) % 4
			c.After(400 * 1000000) // 400ms frame cycle
		}

		box.Draw(func(painter *ui.Painter, r ui.Rect) {
			s.drawMascotSprite(painter, r, state, frame, p)
		})
	})
}

// px draws a 1-DIP pixel block at (x,y) with width w, height h.
func px(p *ui.Painter, x, y, w, h float32, c ui.Color) {
	p.Fill(ui.Rect{X: x, Y: y, W: w, H: h}, c, 0)
}

// drawMascotSprite renders the original Pi pixel character (18x18). The
// design: small rounded body, antenna, two eyes, a mouth line. Expression
// changes per state. Pixel size is 1 DIP.
func (s *appState) drawMascotSprite(p *ui.Painter, r ui.Rect, state mascotState, frame int, pal palette) {
	x, y := r.X, r.Y
	bodyColor := pal.accent
	eyeColor := pal.text
	featureColor := ui.Hex("#ffffff")

	// Antenna stem: 1x3 at center (or shifted for tool).
	antennaColor := bodyColor
	if state == mascotFailed {
		antennaColor = pal.danger
	} else if state == mascotDone {
		antennaColor = pal.success
	}
	ax := x + 9
	ay := y + 1
	if state == mascotTool {
		if frame%2 == 0 {
			ax = x + 7
		} else {
			ax = x + 11
		}
	}
	px(p, ax, ay, 1, 3, antennaColor)

	// Antenna tip: 2x2 when animated (thinking), 1x1 otherwise.
	if state == mascotThinking && frame%2 == 1 {
		p.Fill(ui.Rect{X: x + 8, Y: y, W: 3, H: 2}, antennaColor, 1)
	} else {
		px(p, ax, ay-1, 1, 1, antennaColor)
	}

	// Body: rounded rect centered.
	p.Fill(ui.Rect{X: x + 5, Y: y + 4, W: 8, H: 10}, bodyColor, 2)

	// Eyes: 2x2 each at (6,8) and (11,8) relative.
	switch state {
	case mascotIdle:
		px(p, x+6, y+8, 2, 2, eyeColor)
		px(p, x+11, y+8, 2, 2, eyeColor)
	case mascotThinking:
		dy := float32((frame % 4) - 1)
		px(p, x+6, y+8+dy, 2, 2, eyeColor)
		px(p, x+11, y+8+dy, 2, 2, eyeColor)
	case mascotTool:
		px(p, x+6, y+9, 2, 1, eyeColor)
		px(p, x+11, y+9, 2, 1, eyeColor)
	case mascotOutput:
		px(p, x+6, y+7, 2, 3, eyeColor)
		px(p, x+11, y+7, 2, 3, eyeColor)
	case mascotWaiting:
		px(p, x+6, y+9, 2, 1, eyeColor)
		px(p, x+11, y+9, 2, 1, eyeColor)
	case mascotFailed:
		px(p, x+6, y+7, 1, 1, featureColor)
		px(p, x+7, y+8, 1, 1, featureColor)
		px(p, x+6, y+9, 1, 1, featureColor)
		px(p, x+7, y+10, 1, 1, featureColor)
		px(p, x+11, y+7, 1, 1, featureColor)
		px(p, x+12, y+8, 1, 1, featureColor)
		px(p, x+11, y+9, 1, 1, featureColor)
		px(p, x+12, y+10, 1, 1, featureColor)
	case mascotDone:
		px(p, x+6, y+9, 1, 1, eyeColor)
		px(p, x+7, y+8, 1, 1, eyeColor)
		px(p, x+8, y+9, 1, 1, eyeColor)
		px(p, x+11, y+9, 1, 1, eyeColor)
		px(p, x+12, y+8, 1, 1, eyeColor)
		px(p, x+13, y+9, 1, 1, eyeColor)
	}

	// Mouth (4px wide at y+12).
	switch state {
	case mascotIdle:
		px(p, x+7, y+12, 4, 1, eyeColor)
	case mascotThinking:
		px(p, x+8, y+12, 2, 2, eyeColor)
	case mascotOutput:
		px(p, x+7, y+12, 4, 2, eyeColor)
	case mascotTool:
		px(p, x+7, y+12, 4, 1, eyeColor.Alpha(.6))
	case mascotWaiting:
		px(p, x+8, y+12, 2, 1, eyeColor.Alpha(.4))
	case mascotFailed:
		px(p, x+7, y+13, 1, 1, eyeColor)
		px(p, x+8, y+12, 2, 1, eyeColor)
		px(p, x+10, y+13, 1, 1, eyeColor)
	case mascotDone:
		px(p, x+7, y+12, 1, 1, eyeColor)
		px(p, x+8, y+13, 2, 1, eyeColor)
		px(p, x+10, y+12, 1, 1, eyeColor)
	}
}
