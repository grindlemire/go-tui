package tui

import (
	"os"
	"strings"
	"time"
)

const (
	// How long to wait for the terminal to report its cursor position.
	cursorReportTimeout = 200 * time.Millisecond
	resizeSettleMax     = 2 * time.Second
)

// The size must hold this long before the widget is redrawn, so dragging a
// window edge costs one redraw instead of one per column. Tests shorten it.
var resizeSettle = 100 * time.Millisecond

// cursorCell is a 0-based screen position the terminal reported.
type cursorCell struct{ row, col int }

// cursorQuerier is implemented by terminals that can report where the cursor is.
type cursorQuerier interface {
	queryCursorPosition()
}

// cursorReportReader is implemented by readers that can separate a cursor
// report from the keys around it.
type cursorReportReader interface {
	expectCursorReport() <-chan cursorCell
}

// parkInlineCursor moves the cursor to a cell of the widget and remembers it.
// After a resize the terminal reports where that cell went.
func (a *App) parkInlineCursor(x, y int) {
	x = max(min(x, a.buffer.Width()-1), 0)
	a.terminal.SetCursor(x, a.inlineStartRow+y)
	a.inlineCursorX, a.inlineCursorY = x, y
	a.inlineCursorKnown = true
}

// canLocateInline reports whether the terminal can be asked where the widget is.
func (a *App) canLocateInline() bool {
	if !a.inlineCursorKnown || a.manualCursor || a.cursorReportsDead || !a.opened.Load() {
		return false
	}
	_, canAsk := a.terminal.(cursorQuerier)
	_, canRead := a.reader.(cursorReportReader)
	return canAsk && canRead
}

// syncInlineSize catches a resize whose event has not been handled yet, so
// nothing is written at rows the terminal has already moved.
func (a *App) syncInlineSize() {
	if a.inAlternateScreen || a.inlineHeight == 0 || !a.canLocateInline() {
		return
	}
	width, termHeight := a.terminal.Size()
	if width != a.inlineTermWidth || termHeight != a.inlineTermHeight {
		a.syncInlineGeometryOnResize(width, termHeight)
	}
}

// syncInlineGeometryOnResize repositions the widget after a terminal resize.
func (a *App) syncInlineGeometryOnResize(width, termHeight int) {
	if a.relocateInlineWidget() {
		return
	}
	a.inlineTermWidth, a.inlineTermHeight = width, termHeight
	a.estimateInlineGeometry(width, termHeight)
}

// relocateInlineWidget asks the terminal where the widget is now, erases it
// there and leaves the start row where the next frame should draw. Terminals
// rewrap long rows when the width changes, so the old rows can't be assumed.
// Returns false if the terminal can't say.
func (a *App) relocateInlineWidget() bool {
	if !a.canLocateInline() {
		return false
	}

	var width, termHeight int
	var at cursorCell
	for deadline := time.Now().Add(resizeSettleMax); ; {
		width, termHeight = a.settledSize(deadline)
		var ok bool
		if at, ok = a.askCursorPosition(); !ok {
			return false
		}
		w, h := a.terminal.Size()
		if (w == width && h == termHeight) || time.Now().After(deadline) {
			break
		}
	}

	top := min(max(a.inlineTopFromCursor(at, width, termHeight), 0), max(termHeight-1, 0))
	start := top
	// Narrowing leaves the blank rows below, where most terminals use them up
	// for the next narrowing instead of scrolling history away.
	toBottom := width >= a.inlineTermWidth || termHeight > a.inlineTermHeight
	if a.cursorLagsWrap && !toBottom {
		// xterm.js scrolls wrapped rows away even with blank rows below. Leave
		// room for the next narrowing, or the widget would end up in scrollback.
		start = max(start, 2*a.inlineHeight)
	}
	start = max(min(start, termHeight-a.inlineHeight), 0)

	a.terminal.SetCursor(0, top)
	a.terminal.ClearToEnd()
	if start < top {
		a.scrollInlineHistory(top, top-start)
	}

	a.ensureInlineSession()
	if width != a.inlineTermWidth {
		a.inlineSession.rewrapPartial(width)
	}
	// Rows still blank at the top from the last growth, if nothing moved since.
	blank := 0
	if a.inlineLayout.valid && width == a.inlineTermWidth && top == a.inlineStartRow {
		blank = min(a.inlineLayout.contentStartRow, start)
	}
	a.inlineLayout.invalidate(start)
	a.inlineLayout.rowsBelow = max(termHeight-start-a.inlineHeight, 0)
	if n := a.inlineLayout.rowsBelow; toBottom && n > 0 {
		a.lowerInlineHistory(start, n)
		start += n
		a.inlineLayout = inlineLayoutState{
			historyCapacity: start,
			contentStartRow: blank + n,
			visibleRows:     start - blank - n,
			valid:           true,
		}
	}
	a.inlineStartRow = start
	a.inlineClearPending = false
	a.inlineTermWidth, a.inlineTermHeight = width, termHeight
	a.buffer.Resize(width, a.inlineHeight)
	a.parkInlineCursor(0, 0)
	a.needsFullRedraw = true
	return true
}

// settledSize returns the terminal size, first waiting for a resize in
// progress to stop.
func (a *App) settledSize(deadline time.Time) (width, termHeight int) {
	width, termHeight = a.terminal.Size()
	if width == a.inlineTermWidth && termHeight == a.inlineTermHeight {
		return width, termHeight
	}
	for time.Now().Before(deadline) {
		select {
		case <-time.After(resizeSettle):
		case <-a.stopCh:
			return width, termHeight
		}
		w, h := a.terminal.Size()
		if w == width && h == termHeight {
			break
		}
		width, termHeight = w, h
	}
	return width, termHeight
}

// askCursorPosition blocks the event loop until the terminal answers. The
// reader runs on its own goroutine and passes the answer here directly.
func (a *App) askCursorPosition() (cursorCell, bool) {
	reports := a.reader.(cursorReportReader).expectCursorReport()
	a.terminal.(cursorQuerier).queryCursorPosition()
	select {
	case at := <-reports:
		a.cursorReportsSeen = true
		return at, true
	case <-a.stopCh:
	case <-time.After(cursorReportTimeout):
		// Don't stall every resize on a terminal that never answers.
		a.cursorReportsDead = !a.cursorReportsSeen
	}
	return cursorCell{}, false
}

// inlineTopFromCursor works back from the reported cursor to the widget's first
// row, given how many rows the terminal wrapped each painted row into.
func (a *App) inlineTopFromCursor(at cursorCell, width, termHeight int) int {
	if a.rowsTruncate {
		return at.row - a.inlineCursorY
	}

	cx, cy := a.inlineCursorX, a.inlineCursorY
	wrapped := cx / max(width, 1) // rows into its own wrapped row the cursor is
	extra := make([]int, a.buffer.Height())
	above, after, blank := 0, 0, 0
	for y := range extra {
		extra[y] = a.buffer.wrappedRows(y, width) - 1
		switch {
		case y < cy:
			above += extra[y]
		case y == cy:
			after = extra[y] - wrapped
		case a.buffer.contentWidth(a.buffer.front, y) == 0:
			blank++ // Counts only if a painted row follows.
		default:
			after += blank + 1 + extra[y]
			blank = 0
		}
	}

	// Rows wrapping above the cursor push it down, unless the screen is full,
	// when it sits just above the rows painted after it. A cursor below that
	// limit, or one that didn't move, means xterm.js in an app that, unlike
	// VS Code, doesn't say so in its environment.
	lowest := termHeight - 1 - after
	unmoved := above > 0 && at.row == a.inlineStartRow+cy && at.row != lowest
	if at.row > lowest || unmoved {
		a.cursorLagsWrap = true
	}
	if a.cursorLagsWrap {
		// It also drops rows below the cursor to get shorter, before wrapping.
		if termHeight < a.inlineTermHeight {
			kept := cy + max(termHeight-1-a.inlineStartRow-cy, 0)
			for y := kept + 1; y < len(extra); y++ {
				extra[y] = 0
			}
		}
		return at.row - xtermJSCursorOffset(cy, extra)
	}
	return at.row - wrapped - above - cy
}

// xtermJSCursorOffset returns how far below the widget's first row xterm.js
// (VS Code) leaves the cursor once row y has been wrapped onto extra[y] more
// rows. It wraps from the bottom up and moves the cursor down for every added
// row, even one below it, but doesn't wrap the row the cursor is on at the time.
func xtermJSCursorOffset(cursorY int, extra []int) int {
	at := cursorY
	for y := len(extra) - 1; y >= 0; y-- {
		if y != at {
			at += extra[y]
		}
	}
	return at
}

// terminalTruncatesRows reports whether the terminal cuts long rows off when it
// narrows. Nearly all terminals wrap them, and there is no way to ask.
func terminalTruncatesRows() bool {
	if os.Getenv("TMUX") != "" {
		return false
	}
	return os.Getenv("XTERM_VERSION") != "" || os.Getenv("STY") != "" || os.Getenv("TERM") == "linux"
}

// scrollInlineHistory scrolls the rows above row bottom up by n, into the
// terminal's scrollback.
func (a *App) scrollInlineHistory(bottom, n int) {
	var seq strings.Builder
	inlineAppendScrollUp(&seq, 0, bottom-1, n)
	if seq.Len() > 0 {
		_, _ = a.terminal.WriteDirect([]byte(seq.String()))
	}
}

// lowerInlineHistory moves the first rows of the screen down by n, leaving
// blank rows at the top.
func (a *App) lowerInlineHistory(rows, n int) {
	var seq strings.Builder
	inlineAppendScrollDown(&seq, 0, rows+n-1, n)
	if seq.Len() > 0 {
		_, _ = a.terminal.WriteDirect([]byte(seq.String()))
	}
}
