package tui

import (
	"fmt"
	"strings"
)

func inlineAppendWriteLine(seq *strings.Builder, row int, text string) {
	if row < 0 {
		return
	}
	seq.WriteString(fmt.Sprintf("\033[%d;1H\033[2K", row+1))
	seq.WriteString(text)
}

// inlineAppendUpdateLine overwrites an existing row in-place. Identical to
// inlineAppendWriteLine — separated for semantic clarity in call sites.
func inlineAppendUpdateLine(seq *strings.Builder, row int, text string) {
	inlineAppendWriteLine(seq, row, text)
}

func inlineAppendScrollUp(seq *strings.Builder, topRow, bottomRow, n int) {
	if n < 1 || topRow < 0 || bottomRow < 0 || topRow > bottomRow {
		return
	}
	seq.WriteString(fmt.Sprintf("\033[%d;%dr", topRow+1, bottomRow+1))
	seq.WriteString(fmt.Sprintf("\033[%d;1H", bottomRow+1))
	for range n {
		seq.WriteString("\n")
	}
	seq.WriteString("\033[r")
}

// inlineAppendScrollDown scrolls the given rows down by n, dropping the bottom
// rows and leaving blank rows at the top.
func inlineAppendScrollDown(seq *strings.Builder, topRow, bottomRow, n int) {
	if n < 1 || topRow < 0 || topRow >= bottomRow {
		return
	}
	fmt.Fprintf(seq, "\033[%d;%dr\033[%d;1H%s\033[r", topRow+1, bottomRow+1, topRow+1, strings.Repeat("\033M", n))
}

func inlineAppendClearRows(seq *strings.Builder, startRow, count int) {
	if startRow < 0 || count < 1 {
		return
	}
	for i := range count {
		row := startRow + i
		seq.WriteString(fmt.Sprintf("\033[%d;1H\033[2K", row+1))
	}
}
