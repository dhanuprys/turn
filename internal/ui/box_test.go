package ui

import (
	"bytes"
	"strings"
	"testing"
)

func TestStripANSI(t *testing.T) {
	raw := "\033[1;33mHello\033[0m \033[0;36mWorld\033[0m"
	clean := StripANSI(raw)
	if clean != "Hello World" {
		t.Errorf("expected 'Hello World', got '%s'", clean)
	}
}

func TestVisibleWidth(t *testing.T) {
	raw := "\033[1;32m● ACTIVE\033[0m"
	expected := 8 // "● ACTIVE"
	vw := VisibleWidth(raw)
	if vw != expected {
		t.Errorf("expected visible width %d, got %d", expected, vw)
	}
}

func TestPadRightAndLeft(t *testing.T) {
	colored := "\033[0;36m:20250\033[0m"
	padded := PadRight(colored, 10)
	if VisibleWidth(padded) != 10 {
		t.Errorf("expected PadRight visible width 10, got %d", VisibleWidth(padded))
	}

	leftPadded := PadLeft(colored, 10)
	if VisibleWidth(leftPadded) != 10 {
		t.Errorf("expected PadLeft visible width 10, got %d", VisibleWidth(leftPadded))
	}
}

func TestCardRender(t *testing.T) {
	var buf bytes.Buffer
	card := NewCard("Test Card")
	card.AddLine("Line 1", "Line 2")
	card.AddDivider()
	card.AddLine("Footer line")
	card.Render(&buf)

	out := buf.String()
	if !strings.Contains(out, "Test Card") {
		t.Errorf("expected card to contain title 'Test Card'")
	}
	if !strings.Contains(out, "Line 1") || !strings.Contains(out, "Line 2") {
		t.Errorf("expected card to contain content lines")
	}
	if !strings.Contains(out, "╭─") || !strings.Contains(out, "╰") {
		t.Errorf("expected card to have rounded corners")
	}
	if !strings.Contains(out, "├") || !strings.Contains(out, "┤") {
		t.Errorf("expected card to have divider")
	}
}
