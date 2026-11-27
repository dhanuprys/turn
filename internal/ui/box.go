package ui

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

var ansiRegex = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

// StripANSI removes all ANSI escape sequences from a string.
func StripANSI(s string) string {
	return ansiRegex.ReplaceAllString(s, "")
}

// VisibleWidth returns the rune count of a string excluding ANSI escape codes.
func VisibleWidth(s string) int {
	return utf8.RuneCountInString(StripANSI(s))
}

// PadRight pads s with spaces until its visible width equals width.
func PadRight(s string, width int) string {
	vw := VisibleWidth(s)
	if vw >= width {
		return s
	}
	return s + strings.Repeat(" ", width-vw)
}

// PadLeft pads s on the left with spaces until its visible width equals width.
func PadLeft(s string, width int) string {
	vw := VisibleWidth(s)
	if vw >= width {
		return s
	}
	return strings.Repeat(" ", width-vw) + s
}

// IsTerminal returns true if the file descriptor is an interactive terminal and NO_COLOR is not set.
func IsTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// Card represents a rounded box container with optional title, dividers, and styling.
type Card struct {
	Title       string
	TitleColor  string
	BorderColor string
	Width       int
	Lines       []string
	Dividers    map[int]bool // line indices after which a divider should be drawn
}

// NewCard creates a new Card with default styling.
func NewCard(title string) *Card {
	return &Card{
		Title:       title,
		TitleColor:  Cyan,
		BorderColor: Cyan,
		Width:       82,
		Dividers:    make(map[int]bool),
	}
}

// AddLine adds one or more lines of content to the card.
func (c *Card) AddLine(lines ...string) *Card {
	c.Lines = append(c.Lines, lines...)
	return c
}

// AddDivider marks the current bottom of the card with a horizontal divider line.
func (c *Card) AddDivider() *Card {
	if len(c.Lines) > 0 {
		c.Dividers[len(c.Lines)-1] = true
	}
	return c
}

// Render writes the formatted card to w.
func (c *Card) Render(w io.Writer) {
	// 1. Calculate dynamic width
	width := c.Width
	if width <= 0 {
		width = 82
	}

	// Auto-expand if content or title exceeds specified width
	titleVW := VisibleWidth(c.Title)
	if titleVW+8 > width {
		width = titleVW + 8
	}
	for _, l := range c.Lines {
		lvw := VisibleWidth(l)
		if lvw+8 > width {
			width = lvw + 8
		}
	}
	if width > 120 {
		width = 120
	}

	bColor := c.BorderColor
	if bColor == "" {
		bColor = Cyan
	}
	tColor := c.TitleColor
	if tColor == "" {
		tColor = Cyan
	}

	innerWidth := width - 6 // "│  " + content + "  │"
	if innerWidth < 10 {
		innerWidth = 10
	}

	// 2. Render Top Border
	if c.Title != "" {
		remaining := width - 5 - titleVW
		if remaining < 2 {
			remaining = 2
		}
		fmt.Fprintf(w, "%s╭─ %s%s%s %s%s╮%s\n",
			bColor, tColor, c.Title, Reset, bColor, strings.Repeat("─", remaining), Reset)
	} else {
		fmt.Fprintf(w, "%s╭%s╮%s\n", bColor, strings.Repeat("─", width-2), Reset)
	}

	// 3. Render Lines
	for i, l := range c.Lines {
		padded := PadRight(l, innerWidth)
		fmt.Fprintf(w, "%s│%s  %s  %s│%s\n", bColor, Reset, padded, bColor, Reset)

		if c.Dividers[i] {
			fmt.Fprintf(w, "%s├%s┤%s\n", bColor, strings.Repeat("─", width-2), Reset)
		}
	}

	// 4. Render Bottom Border
	fmt.Fprintf(w, "%s╰%s╯%s\n", bColor, strings.Repeat("─", width-2), Reset)
}
