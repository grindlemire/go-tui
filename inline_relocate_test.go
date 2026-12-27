//go:build !windows

package tui

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// wrappingTerminal wraps long rows when it narrows, as real terminals do, and
// answers cursor queries. It is also the app's reader.
type wrappingTerminal struct {
	*EmulatorTerminal
	xtermJS bool // leave the cursor where xterm.js does
	silent  bool // never answer
	queries int
	reports cursorReports
}

func (w *wrappingTerminal) PollEvent(time.Duration) (Event, bool) { return nil, false }
func (w *wrappingTerminal) Close() error                          { return nil }
func (w *wrappingTerminal) expectCursorReport() <-chan cursorCell { return w.reports.expect() }
func (w *wrappingTerminal) queryCursorPosition() {
	w.queries++
	if !w.silent {
		w.reports.extract(fmt.Appendf(nil, "\x1b[%d;%dR", w.cursorRow+1, w.cursorCol+1))
	}
}

func (w *wrappingTerminal) resize(width, height int) {
	rows := make([]string, w.height)
	last := 0
	for y := range rows {
		rows[y] = strings.TrimRight(string(w.screen[y]), " ")
		if rows[y] != "" || y == w.cursorRow {
			last = y
		}
	}
	if !w.xtermJS {
		rows = rows[:last+1] // Blank rows at the bottom make room.
	}

	if w.xtermJS && height < w.height {
		// It drops the rows below the cursor before scrolling any away.
		rows = rows[:max(height, w.cursorRow+1)]
	}

	cursor := w.cursorRow
	var out []string
	for y := len(rows) - 1; y >= 0; y-- {
		var parts []string
		for r := []rune(rows[y]); len(r) > width; r = []rune(rows[y]) {
			parts = append(parts, string(r[:width]))
			rows[y] = string(r[width:])
		}
		parts = append(parts, rows[y])
		if w.xtermJS && y == cursor {
			parts = parts[:1]
		}
		if w.xtermJS || y < w.cursorRow {
			cursor += len(parts) - 1
		}
		out = append(parts, out...)
	}

	base := max(len(out)-height, 0)
	if w.xtermJS && height > w.height {
		// It adds the new rows at the bottom, but still scrolls wrapped rows away.
		base = len(out) - w.height
	}
	next := NewEmulatorTerminal(width, height)
	next.scrollback = append(slices.Clone(w.scrollback), out[:base]...)
	for y, row := range out[base:] {
		copy(next.screen[y], []rune(row))
	}
	next.cursorRow, next.cursorCol = cursor-base, min(w.cursorCol, width-1)
	w.EmulatorTerminal = next
}

func newWrappingApp(t *testing.T, xtermJS, vscode bool) (*App, *wrappingTerminal) {
	t.Helper()
	settle := resizeSettle
	resizeSettle = time.Millisecond
	t.Cleanup(func() { resizeSettle = settle })

	const width, height, inline = 40, 16, 3
	term := &wrappingTerminal{EmulatorTerminal: NewEmulatorTerminal(width, height), xtermJS: xtermJS}
	term.reports.ch = make(chan cursorCell, 1)
	program := ""
	if vscode {
		program = "vscode"
	}
	t.Setenv("TERM_PROGRAM", program)
	t.Setenv("XTERM_VERSION", "")
	t.Setenv("STY", "")
	app := &App{
		terminal: term, reader: term, stopCh: make(chan struct{}),
		inlineHeight: inline, focus: newFocusManager(), mounts: newMountState(),
	}
	app.setupInlineScreen(width, height)
	app.opened.Store(true)
	box := New(WithWidthPercent(100), WithHeight(3), WithBorder(BorderSingle), WithFocusable(true))
	box.SetCursorSource(func() (int, int, bool) { return 0, 0, true })
	app.SetRoot(box)
	app.focus.SetFocus(box)
	app.renderFrame()
	for i := range 20 {
		app.PrintAboveln("history %02d", i)
	}
	app.renderFrame()
	return app, term
}

// assertOneWidget checks that the only box anywhere is the one just painted,
// directly under the history, and that no history was lost or repeated.
func assertOneWidget(t *testing.T, term *wrappingTerminal, history int) {
	t.Helper()
	var rows []string
	for _, r := range term.screen {
		rows = append(rows, strings.TrimRight(string(r), " "))
	}
	all := strings.Join(append(slices.Clone(term.scrollback), rows...), "\n")
	for _, corner := range []string{"┌", "┐", "└", "┘"} {
		if n := strings.Count(all, corner); n != 1 {
			t.Fatalf("%d of %q, want 1:\n%s", n, corner, all)
		}
	}
	if n := strings.Count(all, "│"); n != 2 {
		t.Fatalf("%d box sides, want 2:\n%s", n, all)
	}
	for i := range history {
		if n := strings.Count(all, fmt.Sprintf("history %02d", i)); n != 1 {
			t.Fatalf("history %02d appears %d times:\n%s", i, n, all)
		}
	}
}

func TestInlineRelocate_AfterRewrap(t *testing.T) {
	sizes := map[string][][2]int{
		"narrower":             {{30, 16}},
		"much narrower":        {{12, 16}},
		"narrower then wider":  {{30, 16}, {40, 16}},
		"wider then back":      {{50, 16}, {40, 16}},
		"column by column":     {{39, 16}, {38, 16}, {37, 16}, {36, 16}, {35, 16}, {34, 16}, {33, 16}},
		"narrower and shorter": {{30, 10}, {40, 16}},
		"narrower and taller":  {{30, 22}, {40, 16}},
		"shorter then taller":  {{40, 8}, {40, 20}},
	}
	for _, xtermJS := range []bool{false, true} {
		for name, steps := range sizes {
			t.Run(fmt.Sprintf("xterm.js=%v/%s", xtermJS, name), func(t *testing.T) {
				app, term := newWrappingApp(t, xtermJS, false)
				for _, s := range steps {
					term.resize(s[0], s[1])
					app.Dispatch(ResizeEvent{Width: s[0], Height: s[1]})
					app.renderFrame()
					assertOneWidget(t, term, 20)
				}
				app.PrintAboveln("history 20")
				app.renderFrame()
				assertOneWidget(t, term, 21)
			})
		}
	}
}

// Output and height changes can run before the resize event is handled.
func TestInlineRelocate_BeforeResizeEvent(t *testing.T) {
	ops := map[string]func(*App){
		"print":  func(a *App) { a.PrintAboveln("history 20") },
		"grow":   func(a *App) { a.SetInlineHeight(5); a.renderFrame(); a.PrintAboveln("history 20") },
		"render": func(a *App) { a.renderFrame(); a.PrintAboveln("history 20") },
		"overlay": func(a *App) {
			_ = a.EnterAlternateScreen()
			_ = a.ExitAlternateScreen()
			a.PrintAboveln("history 20")
		},
	}
	for name, op := range ops {
		t.Run(name, func(t *testing.T) {
			app, term := newWrappingApp(t, false, false)
			term.resize(30, 16)
			op(app)
			app.renderFrame()
			assertOneWidget(t, term, 21)
		})
	}
}

// Taller first leaves blank rows below, where only the environment tells
// xterm.js apart.
func TestInlineRelocate_VSCodeTallerThenNarrower(t *testing.T) {
	app, term := newWrappingApp(t, true, true)
	for _, s := range [][2]int{{40, 24}, {30, 24}, {40, 24}} {
		term.resize(s[0], s[1])
		app.Dispatch(ResizeEvent{Width: s[0], Height: s[1]})
		app.renderFrame()
	}
	assertOneWidget(t, term, 20)
}

func TestInlineRelocate_SilentTerminalAskedOnce(t *testing.T) {
	app, term := newWrappingApp(t, false, false)
	term.silent = true
	for _, width := range []int{39, 38, 37} {
		term.resize(width, 16)
		app.Dispatch(ResizeEvent{Width: width, Height: 16})
		app.renderFrame()
	}
	if term.queries != 1 {
		t.Errorf("queries = %d, want 1", term.queries)
	}
	if app.buffer.Width() != 37 {
		t.Errorf("buffer width = %d, want 37", app.buffer.Width())
	}
}

func TestInlineRelocate_TruncatingTerminal(t *testing.T) {
	app, term := newWrappingApp(t, false, false)
	app.rowsTruncate = true
	old := term.EmulatorTerminal
	next := NewEmulatorTerminal(30, 16)
	next.scrollback = old.scrollback
	for y := range next.screen {
		copy(next.screen[y], old.screen[y])
	}
	next.cursorRow, next.cursorCol = old.cursorRow, old.cursorCol
	term.EmulatorTerminal = next
	app.Dispatch(ResizeEvent{Width: 30, Height: 16})
	app.renderFrame()
	assertOneWidget(t, term, 20)
}

// A window that grows leaves blank rows below the widget. The widget goes back
// to the bottom with its history, and output uses up the rows this blanks at
// the top before anything scrolls away.
func TestInlineRelocate_GrowthReturnsToBottom(t *testing.T) {
	sizes := map[string][][2]int{
		"taller":               {{40, 22}},
		"taller twice":         {{40, 20}, {40, 24}},
		"wider":                {{50, 16}},
		"narrower then wider":  {{30, 16}, {40, 16}},
		"narrower and taller":  {{30, 24}},
		"shorter then taller":  {{40, 8}, {40, 20}},
		"wider and taller":     {{60, 24}},
		"narrow, wide, narrow": {{30, 16}, {40, 16}, {30, 16}, {40, 16}},
	}
	for _, xtermJS := range []bool{false, true} {
		for name, steps := range sizes {
			t.Run(fmt.Sprintf("xterm.js=%v/%s", xtermJS, name), func(t *testing.T) {
				app, term := newWrappingApp(t, xtermJS, xtermJS)
				for _, s := range steps {
					term.resize(s[0], s[1])
					app.Dispatch(ResizeEvent{Width: s[0], Height: s[1]})
					app.renderFrame()
				}
				assertOneWidget(t, term, 20)
				if want := term.height - 3; app.inlineStartRow != want {
					t.Fatalf("start row = %d, want %d", app.inlineStartRow, want)
				}
				if got := strings.TrimSpace(string(term.screen[term.height-4])); got != "history 19" {
					t.Fatalf("row above the widget = %q, want the last history row", got)
				}

				scrolled, blank := len(term.scrollback), app.inlineLayout.contentStartRow
				for i := range blank {
					app.PrintAboveln("history %02d", 20+i)
				}
				app.renderFrame()
				assertOneWidget(t, term, 20+blank)
				// Using up row 0 scrolls it off, but it is blank.
				if got := strings.Join(term.scrollback[scrolled:], "|"); got != "" {
					t.Errorf("scrolled away %q while %d rows were blank", got, blank)
				}
			})
		}
	}
}

func TestCursorReports_Extract(t *testing.T) {
	type tc struct {
		pending int32
		in      string
		rest    string
		held    string
		want    *cursorCell
	}
	tests := map[string]tc{
		"not expected":      {in: "\x1b[1;5R", rest: "\x1b[1;5R"},
		"alone":             {pending: 1, in: "\x1b[12;4R", want: &cursorCell{11, 3}},
		"between keys":      {pending: 1, in: "ab\x1b[12;4Rcd", rest: "abcd", want: &cursorCell{11, 3}},
		"cut off":           {pending: 1, in: "\x1b[12;", held: "\x1b[12;"},
		"escape key":        {pending: 1, in: "\x1b", rest: "\x1b"},
		"arrow key":         {pending: 1, in: "\x1b[A", rest: "\x1b[A"},
		"late then current": {pending: 2, in: "\x1b[1;1R\x1b[7;2R", want: &cursorCell{6, 1}},
		"only the late one": {pending: 2, in: "\x1b[1;1R"},
		"F3 after a report": {pending: 1, in: "\x1b[7;2R\x1b[1;5R", rest: "\x1b[1;5R", want: &cursorCell{6, 1}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			c := cursorReports{ch: make(chan cursorCell, 1)}
			c.pending.Store(tt.pending)
			rest, held := c.extract([]byte(tt.in))
			if !bytes.Equal(rest, []byte(tt.rest)) || !bytes.Equal(held, []byte(tt.held)) {
				t.Errorf("extract = %q, %q; want %q, %q", rest, held, tt.rest, tt.held)
			}
			select {
			case got := <-c.ch:
				if tt.want == nil || got != *tt.want {
					t.Errorf("report = %+v, want %+v", got, tt.want)
				}
			default:
				if tt.want != nil {
					t.Errorf("no report, want %+v", *tt.want)
				}
			}
		})
	}
}

func TestInlineSession_RewrapPartial(t *testing.T) {
	type tc struct {
		line  string
		col   int
		width int
		want  string
		wantC int
	}
	tests := map[string]tc{
		"fits":         {line: "abc", col: 3, width: 5, want: "abc", wantC: 3},
		"plain":        {line: "abcdefgh", col: 8, width: 5, want: "fgh", wantC: 3},
		"keeps styles": {line: "\x1b[31mabcdefgh", col: 8, width: 5, want: "\x1b[31mfgh", wantC: 3},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			s := &inlineSession{partialLine: []byte(tt.line), partialCol: tt.col, partialVisible: true}
			s.rewrapPartial(tt.width)
			if string(s.partialLine) != tt.want || s.partialCol != tt.wantC {
				t.Errorf("got %q col %d, want %q col %d", s.partialLine, s.partialCol, tt.want, tt.wantC)
			}
		})
	}
}
