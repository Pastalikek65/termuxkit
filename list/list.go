// Package list is the cursor-and-window model every TUI in this family
// re-implemented slightly wrongly.
//
// The recurring bugs: a hardcoded `if i > 20 { break }` that let the cursor
// travel into rows the view never drew, no tea.WindowSizeMsg handling so the
// layout assumed a fixed terminal, and byte-slicing that cut multi-byte runes in
// half. This model keeps one cursor, one top-of-view offset and the terminal
// size, and it never reports a cursor the caller cannot draw.
package list

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// DefaultHeight is used before the first WindowSizeMsg arrives.
const DefaultHeight = 20

// Model tracks selection and the visible window over N rows.
type Model struct {
	count  int
	cursor int
	top    int
	width  int
	height int

	// SelectedStyle and RowStyle are optional; when nil, rows are returned plain.
	SelectedStyle *lipgloss.Style
	RowStyle      *lipgloss.Style
	// Pointer marks the selected row. Keep it single-width and ASCII: emoji and
	// box-drawing characters are ambiguous-width on Android terminals.
	Pointer string
}

// New returns a model over count rows with a sane default window.
func New(count int) Model {
	if count < 0 {
		count = 0
	}
	return Model{count: count, width: 80, height: DefaultHeight, Pointer: ">"}
}

// Count, Cursor and Top are the only state a view needs.
func (m Model) Count() int  { return m.count }
func (m Model) Cursor() int { return m.cursor }
func (m Model) Top() int    { return m.top }

// VisibleHeight reports how many rows the window draws.
func (m Model) VisibleHeight() int {
	if m.height <= 0 {
		return DefaultHeight
	}
	return m.height
}

// SetCount replaces the row count, keeping the cursor inside the list. An empty
// list parks both at zero instead of leaving a dangling selection.
func (m *Model) SetCount(count int) {
	if count < 0 {
		count = 0
	}
	m.count = count
	m.clamp()
}

// Move shifts the cursor by delta and scrolls the window to keep it visible.
func (m *Model) Move(delta int) {
	if m.count == 0 {
		m.cursor, m.top = 0, 0
		return
	}
	m.cursor += delta
	m.clamp()
	m.scrollTo()
}

// SetCursor jumps to an absolute index.
func (m *Model) SetCursor(i int) {
	m.cursor = i
	m.clamp()
	m.scrollTo()
}

// Page steps by a whole window.
func (m *Model) Page(down bool) {
	d := m.VisibleHeight()
	if !down {
		d = -d
	}
	m.Move(d)
}

// SetSize records the terminal size. height is the number of *rows* available
// for the list, so callers must pass the height minus any header and footer.
func (m *Model) SetSize(width, height int) {
	if width > 0 {
		m.width = width
	}
	if height > 0 {
		m.height = height
	}
	m.clamp()
	m.scrollTo()
}

// HandleMsg consumes WindowSizeMsg and the j/k, arrows, pgup/pgdn, home/end keys
// that every list shares. It reports whether the message was handled, so the
// caller keeps authority over everything else.
func (m *Model) HandleMsg(msg tea.Msg) bool {
	switch t := msg.(type) {
	case tea.WindowSizeMsg:
		m.SetSize(t.Width, t.Height)
		return true
	case tea.KeyMsg:
		switch t.String() {
		case "down", "j":
			m.Move(1)
		case "up", "k":
			m.Move(-1)
		case "pgdown", "ctrl+f":
			m.Page(true)
		case "pgup", "ctrl+b":
			m.Page(false)
		case "home", "g":
			m.SetCursor(0)
		case "end", "G":
			m.SetCursor(m.count - 1)
		default:
			return false
		}
		return true
	}
	return false
}

// Visible reports the slice index range the window draws, always within bounds.
func (m Model) Visible() (start, end int) {
	start, end = m.top, m.top+m.VisibleHeight()
	if m.count == 0 {
		return 0, 0
	}
	if start > m.count {
		start = m.count
	}
	if end > m.count {
		end = m.count
	}
	if end < start {
		end = start
	}
	return start, end
}

// View renders rows selected by render, marking the cursor row. render is never
// called outside the visible window, so a caller can afford to do work in it.
func (m Model) View(render func(index int) string) string {
	start, end := m.Visible()
	pointer := m.Pointer
	if pointer == "" {
		pointer = ">"
	}
	var b strings.Builder
	for i := start; i < end; i++ {
		text := ""
		if render != nil {
			text = render(i)
		}
		text = Clip(text, m.width)
		switch {
		case i == m.cursor && m.SelectedStyle != nil:
			text = m.SelectedStyle.Render(text)
		case m.RowStyle != nil:
			text = m.RowStyle.Render(text)
		}
		if i == m.cursor {
			b.WriteString(pointer + " " + text)
		} else {
			b.WriteString("  " + text)
		}
		if i < end-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

// Clip truncates on rune boundaries and pads with spaces, so a fixed-width
// layout does not jitter when a row is short.
func Clip(s string, width int) string {
	if width <= 0 {
		return s
	}
	if lipgloss.Width(s) <= width {
		return s + strings.Repeat(" ", width-lipgloss.Width(s))
	}
	var (
		b strings.Builder
		w int
	)
	for _, r := range s {
		tw := lipgloss.Width(string(r))
		if w+tw > width-1 {
			break
		}
		b.WriteRune(r)
		w += tw
	}
	return b.String() + ">"
}

func (m *Model) clamp() {
	switch {
	case m.count == 0:
		m.cursor, m.top = 0, 0
	case m.cursor < 0:
		m.cursor = 0
	case m.cursor > m.count-1:
		m.cursor = m.count - 1
	}
}

func (m *Model) scrollTo() {
	h := m.VisibleHeight()
	if m.cursor < m.top {
		m.top = m.cursor
	}
	if m.cursor >= m.top+h {
		m.top = m.cursor - h + 1
	}
	if m.top < 0 {
		m.top = 0
	}
	if m.top > m.count {
		m.top = m.count
	}
}
