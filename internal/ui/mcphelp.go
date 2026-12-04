package ui

import (
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/theme"
)

// MCPHelp shows the stable local address and bearer token.
type MCPHelp struct {
	widget.WidgetBase
	theme      theme.Theme
	on         bool
	url, token string
	problem    string
	status     string
	copyText   func(string) error
	openGuide  func() error
}

// NewMCPHelp returns a hidden card.
func NewMCPHelp(copyText func(string) error, openGuide func() error) *MCPHelp {
	m := &MCPHelp{theme: theme.Pairti(), copyText: copyText, openGuide: openGuide}
	m.SetVisible(true)
	m.SetEnabled(true)
	return m
}

// SetTheme replaces the colours.
func (m *MCPHelp) SetTheme(t theme.Theme) {
	m.theme = t
	m.SetNeedsRedraw(true)
}

// Show opens the card. problem replaces the token line when the listener failed.
func (m *MCPHelp) Show(url, token, problem string) {
	m.on = true
	m.url = url
	m.token = token
	m.problem = problem
	m.status = ""
	m.SetNeedsRedraw(true)
}

// Hide closes the card.
func (m *MCPHelp) Hide() {
	if !m.on {
		return
	}
	m.on = false
	m.SetNeedsRedraw(true)
}

// Shown reports whether the card is open.
func (m *MCPHelp) Shown() bool { return m.on }

// Layout fills the window. The card is placed in Draw.
func (m *MCPHelp) Layout(_ widget.Context, c geometry.Constraints) geometry.Size {
	return c.BiggestFinite(800, 600)
}

// Draw keeps the credential off screen, even after it is copied.
func (m *MCPHelp) Draw(_ widget.Context, canvas widget.Canvas) {
	if !m.on || canvas == nil {
		return
	}
	card := m.card()
	canvas.PushClip(card)
	defer canvas.PopClip()
	canvas.DrawRoundRect(card, rgb(m.theme.Surface), 12)
	canvas.StrokeRoundRect(card, rgb(m.theme.Rule), 12, 1)
	x, y := card.Min.X+16, card.Min.Y+10
	w := card.Width() - 32
	line := func(s string, dy, size float32, color uint32) {
		drawFace(canvas, s, geometry.NewRect(x, y+dy, w, 22), size, rgb(color), false, m.theme.UIFont)
	}
	line("Connect a client to Lens", 0, 16, m.theme.Ink)
	if m.problem != "" {
		line("Local MCP server unavailable", 26, 13, m.theme.Ink)
		for i, row := range wrapWords(m.problem, int(w/8)) {
			if i >= 3 {
				break
			}
			line(row, 50+float32(i)*18, 13, m.theme.Muted)
		}
	} else {
		line(m.url, 26, 13, m.theme.Ink)
		line("Keep Lens open on this Mac.", 49, 13, m.theme.Muted)
	}
	for i, label := range mcpActions {
		if i < 2 && m.problem != "" {
			continue
		}
		r := m.actionRect(i)
		canvas.DrawRoundRect(r, rgb(m.theme.Surface), 5)
		drawFace(canvas, label, geometry.NewRect(r.Min.X+10, r.Min.Y, r.Width()-20, r.Height()), 13, rgb(m.theme.Ink), false, m.theme.UIFont)
	}
	line(m.status, 211, 13, m.theme.Muted)
}

var mcpActions = [...]string{"Copy address", "Copy bearer token", "Open client setup guide…"}

func (m *MCPHelp) actionRect(i int) geometry.Rect {
	c := m.card()
	return geometry.NewRect(c.Min.X+16, c.Min.Y+86+float32(i)*40, c.Width()-32, 32)
}

// Event closes on Escape or a click outside the card.
func (m *MCPHelp) Event(ctx widget.Context, e event.Event) bool {
	if !m.on {
		return false
	}
	if ke, ok := e.(*event.KeyEvent); ok {
		if ke.IsPress() && ke.Key == event.KeyEscape {
			m.Hide()
			invalidate(ctx)
		}
		return true
	}
	me, ok := e.(*event.MouseEvent)
	if !ok || me.MouseType != event.MousePress || me.Button != event.ButtonLeft {
		return true
	}
	if !m.card().Contains(me.Position) {
		m.Hide()
	} else {
		for i := range mcpActions {
			if !m.actionRect(i).Contains(me.Position) || (i < 2 && m.problem != "") {
				continue
			}
			var err error
			switch i {
			case 0:
				err = m.copyText(m.url)
				m.status = "Address copied"
			case 1:
				err = m.copyText(m.token)
				m.status = "Bearer token copied"
			case 2:
				err = m.openGuide()
				if err == nil {
					m.Hide()
				}
			}
			if err != nil {
				m.status = "Action failed: " + err.Error()
			}
			m.SetNeedsRedraw(true)
			break
		}
	}
	invalidate(ctx)
	return true
}

// Children returns nil.
func (m *MCPHelp) Children() []widget.Widget { return nil }

func (m *MCPHelp) card() geometry.Rect {
	win := m.Bounds()
	width := min(460, max(1, win.Width()-16))
	height := min(248, max(1, win.Height()-16))
	return geometry.NewRect(win.Min.X+(win.Width()-width)/2, win.Min.Y+min(72, (win.Height()-height)/2), width, height)
}
