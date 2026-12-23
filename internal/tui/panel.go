package tui

import (
	"fmt"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/jappoman/netrise/internal/game"
)

// panelRect uses terminal cells, never bytes. Rendering, scrolling and mouse
// hit testing all use these same bounds (including the four frame edges).
type panelRect struct{ x, y, width, height int }

func (r panelRect) contains(x, y int) bool {
	return x >= r.x && x < r.x+r.width && y >= r.y && y < r.y+r.height
}

type panelTheme struct {
	text, muted, active, inactive, selected, hint, failure lipgloss.Style
	border                                                 lipgloss.Border
	plain                                                  bool
}

func newPanelTheme(faction game.Faction) panelTheme {
	t := panelTheme{border: lipgloss.RoundedBorder(), plain: os.Getenv("NO_COLOR") != ""}
	if os.Getenv("NETRISE_ASCII") != "" {
		t.border = lipgloss.ASCIIBorder()
	}
	if t.plain {
		return t
	}
	accent := "#a6e3a1"
	if faction == game.Corporation {
		accent = "#e5c890"
	}
	t.text = lipgloss.NewStyle().Foreground(lipgloss.Color("#cdd6f4"))
	t.muted = lipgloss.NewStyle().Foreground(lipgloss.Color("#9399b2"))
	t.active = lipgloss.NewStyle().Foreground(lipgloss.Color(accent)).Bold(true)
	t.inactive = lipgloss.NewStyle().Foreground(lipgloss.Color("#a6adc8"))
	t.selected = lipgloss.NewStyle().Background(lipgloss.Color("#89b4fa")).Foreground(lipgloss.Color("#11111b"))
	t.hint = lipgloss.NewStyle().Foreground(lipgloss.Color("#89b4fa"))
	t.failure = lipgloss.NewStyle().Foreground(lipgloss.Color("#f38ba8")).Bold(true)
	if os.Getenv("NETRISE_HIGH_CONTRAST") != "" {
		t.text = lipgloss.NewStyle().Foreground(lipgloss.Color("15"))
		t.active = t.text.Bold(true)
		t.inactive = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
		t.selected = lipgloss.NewStyle().Foreground(lipgloss.Color("0")).Background(lipgloss.Color("15"))
		t.hint, t.muted = t.text, t.text
		t.failure = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true)
	}
	return t
}

// frame follows gocui's separate content/frame/title passes. Lip Gloss draws
// the bounded frame; title/footer overlays are measured in terminal cells.
func (t panelTheme) frame(title string, r panelRect, rows []string, selected int, focused bool, footer string) string {
	innerWidth, innerHeight := r.width-2, r.height-2
	if innerWidth < 1 || innerHeight < 1 {
		return ""
	}
	content := make([]string, innerHeight)
	for i := range content {
		line := ""
		if i < len(rows) {
			line = rows[i]
		}
		if t.plain {
			line = ansi.Strip(line)
		}
		if os.Getenv("NETRISE_ASCII") != "" {
			line = asciiText(line)
		}
		line = fitCells(line, innerWidth)
		if i == selected {
			if t.plain {
				line = fitCells("> "+ansi.Strip(line), innerWidth)
			} else if focused {
				line = t.selected.Render(ansi.Strip(line))
			} else {
				line = t.active.Render(ansi.Strip(line))
			}
		} else {
			line = t.text.Render(line)
		}
		content[i] = line
	}
	border := t.inactive
	if focused {
		border = t.active
	}
	frameStyle := lipgloss.NewStyle().Border(t.border).Width(r.width).Height(r.height)
	if !t.plain {
		frameStyle = frameStyle.BorderForeground(border.GetForeground())
	}
	lines := strings.Split(frameStyle.Render(strings.Join(content, "\n")), "\n")
	if t.plain && focused {
		title = "* " + title
	}
	if os.Getenv("NETRISE_ASCII") != "" {
		title = strings.ReplaceAll(title, "─", "-")
		title = asciiText(title)
	}
	title = ansi.Truncate(title, max(0, r.width-5), "")
	lines[0] = border.Render(t.border.TopLeft + t.border.Top + title + strings.Repeat(t.border.Top, max(0, innerWidth-1-ansi.StringWidth(title))) + t.border.TopRight)
	if footer != "" {
		footer = ansi.Truncate(footer, max(0, r.width-4), "")
		lines[len(lines)-1] = border.Render(t.border.BottomLeft + strings.Repeat(t.border.Bottom, max(0, innerWidth-ansi.StringWidth(footer)-1)) + footer + t.border.Bottom + t.border.BottomRight)
	}
	return strings.Join(lines, "\n")
}

func fitCells(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = ansi.Truncate(s, width, "")
	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}

func asciiText(s string) string {
	return strings.Map(func(r rune) rune {
		if r > 127 {
			return '?'
		}
		return r
	}, s)
}

// Reflowing composed text would separate frame corners from their edges.
type panelCanvas struct {
	rows  []string
	width int
}

func newPanelCanvas(width, height int) panelCanvas {
	c := panelCanvas{rows: make([]string, height), width: width}
	for i := range c.rows {
		c.rows[i] = strings.Repeat(" ", width)
	}
	return c
}

func (c *panelCanvas) put(r panelRect, text string) {
	for i, line := range strings.Split(text, "\n") {
		y := r.y + i
		if i >= r.height || y < 0 || y >= len(c.rows) {
			continue
		}
		line = fitCells(line, r.width)
		c.rows[y] = ansi.Cut(c.rows[y], 0, r.x) + line + ansi.Cut(c.rows[y], r.x+r.width, c.width)
	}
}

func listWindow(total, selected, capacity int) (int, int) {
	if total == 0 {
		return 0, 0
	}
	selected = min(max(selected, 0), total-1)
	capacity = max(capacity, 1)
	start := max(0, min(selected-capacity+1, total-capacity))
	return start, min(total, start+capacity)
}

func listFooter(selected, total int) string {
	if total == 0 {
		return "0 of 0"
	}
	return fmt.Sprintf("%d of %d", min(max(selected+1, 1), total), total)
}
