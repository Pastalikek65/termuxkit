package list

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func rows(n int) func(int) string {
	return func(i int) string { return fmt.Sprintf("line %03d", i) }
}

// TestCursorNeverTravelsOffScreen is the bug every tool in the family shipped:
// a hardcoded 20-row cutoff with a cursor that could move to 199.
func TestCursorNeverTravelsOffScreen(t *testing.T) {
	m := New(200)
	m.SetSize(60, 10)
	for i := 0; i < 150; i++ {
		m.Move(1)
		start, end := m.Visible()
		if c := m.Cursor(); c < start || c >= end {
			t.Fatalf("after %d moves the cursor (%d) is outside the drawn window [%d,%d)", i, c, start, end)
		}
	}
	view := m.View(rows(200))
	if !strings.Contains(view, "line 149") {
		t.Errorf("the selected row is not on screen:\n%s", view)
	}
	if strings.Contains(view, "line 151") {
		t.Errorf("rows past the window were drawn:\n%s", view)
	}
	if got := len(strings.Split(view, "\n")); got != 10 {
		t.Errorf("view has %d rows, want exactly the 10-row window", got)
	}
}

func TestEmptyListIsSafe(t *testing.T) {
	m := New(0)
	m.Move(5)
	if m.Cursor() != 0 || m.Top() != 0 {
		t.Errorf("empty list moved: cursor=%d top=%d", m.Cursor(), m.Top())
	}
	if s, e := m.Visible(); s != 0 || e != 0 {
		t.Errorf("empty visible range = [%d,%d)", s, e)
	}
	if got := m.View(rows(0)); got != "" {
		t.Errorf("empty view = %q", got)
	}
	m.SetCount(3)
	m.Move(10)
	if m.Cursor() != 2 {
		t.Errorf("after refilling, cursor = %d, want the last row", m.Cursor())
	}
}

func TestResizeKeepsSelectionInView(t *testing.T) {
	m := New(50)
	m.SetSize(60, 20)
	m.SetCursor(45)
	m.SetSize(60, 5)
	start, end := m.Visible()
	if m.Cursor() < start || m.Cursor() >= end {
		t.Errorf("shrinking the window lost the selection: cursor=%d window=[%d,%d)", m.Cursor(), start, end)
	}
	m.SetSize(40, 0) // a zero height must not collapse the view
	if m.VisibleHeight() <= 0 {
		t.Error("zero height disabled the window")
	}
}

func TestPageAndHomeEnd(t *testing.T) {
	m := New(100)
	m.SetSize(60, 10)
	m.Page(true)
	if m.Cursor() != 10 {
		t.Errorf("page down = %d", m.Cursor())
	}
	m.HandleMsg(tea.KeyMsg{Type: tea.KeyEnd})
	if m.Cursor() != 99 {
		t.Errorf("end = %d", m.Cursor())
	}
	m.HandleMsg(tea.KeyMsg{Type: tea.KeyHome})
	if m.Cursor() != 0 || m.Top() != 0 {
		t.Errorf("home = cursor %d top %d", m.Cursor(), m.Top())
	}
	m.HandleMsg(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if m.Cursor() != 0 {
		t.Error("an unrelated key must not move the list")
	}
}

func TestHandleMsgReportsWhatItConsumed(t *testing.T) {
	m := New(10)
	if !m.HandleMsg(tea.WindowSizeMsg{Width: 30, Height: 4}) {
		t.Error("WindowSizeMsg not consumed")
	}
	if m.HandleMsg(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")}) {
		t.Error("unknown key reported as handled")
	}
	if !m.HandleMsg(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")}) {
		t.Error("j not handled")
	}
}

func TestClipCutsOnRuneBoundaries(t *testing.T) {
	if got := Clip("日本語のテキスト", 7); lipgloss.Width(got) > 7 {
		t.Errorf("Clip width = %d for %q, want <= 7", lipgloss.Width(got), got)
	}
	if got := Clip("short", 20); !strings.HasSuffix(got, strings.Repeat(" ", 15)) {
		t.Errorf("short rows must be padded so the layout does not jitter: %q", got)
	}
	if got := Clip("abcdefghij", 4); got != "abc>" {
		t.Errorf("Clip = %q, want \"abc>\"", got)
	}
}

func TestViewScopesRenderCallsToTheWindow(t *testing.T) {
	m := New(1000)
	m.SetSize(60, 8)
	calls := map[int]bool{}
	m.View(func(i int) string { calls[i] = true; return fmt.Sprintf("r%d", i) })
	if len(calls) > 8 {
		t.Errorf("render called %d times for an 8-row window", len(calls))
	}
	for i := range calls {
		if i < 8 {
			continue
		}
		t.Errorf("render reached row %d outside the window", i)
	}
}
