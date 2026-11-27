package ui

// ANSI escape codes for styling terminal output.
const (
	Reset     = "\033[0m"
	Bold      = "\033[1m"
	Dim       = "\033[2m"
	Italic    = "\033[3m"
	Underline = "\033[4m"

	// Classic standard colors
	Red     = "\033[0;31m"
	Green   = "\033[0;32m"
	Yellow  = "\033[1;33m"
	Blue    = "\033[0;34m"
	Cyan    = "\033[0;36m"
	Magenta = "\033[0;35m"
	White   = "\033[1;37m"

	// Modern 256-color accents
	Violet    = "\033[38;5;141m" // Electric Violet / Lavender
	Indigo    = "\033[38;5;105m" // Deep Electric Indigo
	Sky       = "\033[38;5;75m"  // Vivid Sky Blue
	Mint      = "\033[38;5;79m"  // Emerald Mint Green
	Amber     = "\033[38;5;214m" // Warm Amber / Tangerine
	Rose      = "\033[38;5;204m" // Coral Rose Red
	Slate     = "\033[38;5;245m" // Slate Gray
	DarkSlate = "\033[38;5;239m" // Subtle Dark Slate
)
