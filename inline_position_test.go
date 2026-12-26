package tui

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// newFloatTestApp returns an app whose widget draws one marker per row, with
// lines of history above it.
func newFloatTestApp(t *testing.T, termHeight, inlineHeight, lines int) (*App, *EmulatorTerminal) {
	t.Helper()
	app, emu := newInlineTestApp(30, termHeight, inlineHeight)
	root := New(WithDirection(Column))
	for i := range termHeight {
		root.AddChild(New(WithText(fmt.Sprintf("widget%d", i)), WithFlexShrink(0)))
	}
	app.root = root
	for i := range lines {
		app.printAboveRaw(fmt.Sprintf("line%d\n", i))
	}
	paintInline(app)
	return app, emu
}

func paintInline(app *App) {
	app.MarkDirty()
	app.Render()
}

// checkInline asserts the visible history ends right above the widget, every
// line ever printed survives in order without gaps, and the widget is intact
// with only blank rows below it.
func checkInline(t *testing.T, app *App, emu *EmulatorTerminal, wantStart int, wantLast string) {
	t.Helper()
	if app.inlineStartRow != wantStart {
		t.Errorf("start row = %d, want %d\n%s", app.inlineStartRow, wantStart, emu.DumpState())
	}
	if got := emu.ScreenRow(app.inlineStartRow - 1); got != wantLast {
		t.Errorf("row above widget = %q, want %q\n%s", got, wantLast, emu.DumpState())
	}
	for r := app.inlineStartRow; r < emu.height; r++ {
		want := ""
		if i := r - app.inlineStartRow; i < app.inlineHeight {
			want = fmt.Sprintf("widget%d", i)
		}
		if got := emu.ScreenRow(r); got != want {
			t.Errorf("row %d = %q, want %q\n%s", r, got, want, emu.DumpState())
		}
	}

	history := append([]string{}, emu.Scrollback()...)
	for r := range app.inlineStartRow {
		history = append(history, emu.ScreenRow(r))
	}
	next, started := 0, false
	for _, row := range history {
		if row == "" && !started {
			continue
		}
		started = true
		if want := fmt.Sprintf("line%d", next); row != want {
			t.Errorf("history row = %q, want %q\n%s", row, want, emu.DumpState())
			return
		}
		next++
	}
	if want := fmt.Sprintf("line%d", next-1); want != wantLast {
		t.Errorf("history ends at %q, want %q\n%s", want, wantLast, emu.DumpState())
	}
}

func TestInlineShrink_WidgetStaysUnderHistory(t *testing.T) {
	app, emu := newFloatTestApp(t, 14, 8, 14)
	app.SetInlineHeight(3)
	paintInline(app)
	checkInline(t, app, emu, 6, "line13")

	// Growing back uses the blank rows below before moving history.
	scrolled := len(emu.Scrollback())
	app.SetInlineHeight(8)
	paintInline(app)
	checkInline(t, app, emu, 6, "line13")
	app.SetInlineHeight(10)
	paintInline(app)
	checkInline(t, app, emu, 4, "line13")
	if got := len(emu.Scrollback()); got != scrolled+2 {
		t.Errorf("scrollback = %d rows, want %d", got, scrolled+2)
	}
}

func TestInlineShrink_OutputPushesWidgetDown(t *testing.T) {
	type tc struct {
		print func(app *App, from, n int)
	}

	tests := map[string]tc{
		"PrintAbove": {print: func(app *App, from, n int) {
			for i := range n {
				app.PrintAboveln("line%d", from+i)
			}
		}},
		"PrintAbove multi-line": {print: func(app *App, from, n int) {
			var b strings.Builder
			for i := range n {
				fmt.Fprintf(&b, "line%d\n", from+i)
			}
			app.PrintAbove("%s", b.String())
		}},
		"PrintAboveElement": {print: func(app *App, from, n int) {
			el := New(WithDirection(Column))
			for i := range n {
				el.AddChild(New(WithText(fmt.Sprintf("line%d", from+i))))
			}
			app.PrintAboveElement(el)
		}},
		"StreamAbove": {print: func(app *App, from, n int) {
			w := app.StreamAbove()
			for i := range n {
				for _, r := range fmt.Sprintf("line%d", from+i) {
					fmt.Fprint(w, string(r))
				}
				if i < n-1 {
					fmt.Fprint(w, "\n")
				}
			}
			w.Close()
			runQueuedUpdates(app)
		}},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			// Five blank rows below the widget once it shrinks from 8 to 3.
			for n := 1; n <= 9; n++ {
				app, emu := newFloatTestApp(t, 14, 8, 14)
				app.SetInlineHeight(3)
				paintInline(app)
				tt.print(app, 14, n)

				// The rows on screen are right before the next frame too.
				last := fmt.Sprintf("line%d", 13+n)
				checkInline(t, app, emu, min(6+n, 11), last)
				paintInline(app)
				checkInline(t, app, emu, min(6+n, 11), last)
			}
		})
	}
}

func TestInlineShrink_ThenPrintBeforePaint(t *testing.T) {
	app, emu := newFloatTestApp(t, 14, 8, 14)
	app.SetInlineHeight(3)
	app.PrintAboveln("line14")
	paintInline(app)
	checkInline(t, app, emu, 7, "line14")
}

func TestInlineShrink_FromFullHeight(t *testing.T) {
	// A widget that covered the whole terminal leaves no history rows, but
	// output still has room once it shrinks.
	app, emu := newFloatTestApp(t, 10, 3, 4)
	app.SetInlineHeight(10)
	paintInline(app)
	app.SetInlineHeight(3)
	paintInline(app)
	app.PrintAboveln("line4")
	app.PrintAboveln("line5")
	paintInline(app)
	checkInline(t, app, emu, 2, "line5")
}

func TestInlineShrink_AlternateScreenKeepsPosition(t *testing.T) {
	app, emu := newFloatTestApp(t, 14, 8, 14)
	app.SetInlineHeight(3)
	paintInline(app)
	if err := app.EnterAlternateScreen(); err != nil {
		t.Fatal(err)
	}
	if err := app.ExitAlternateScreen(); err != nil {
		t.Fatal(err)
	}
	paintInline(app)
	checkInline(t, app, emu, 6, "line13")
}

func TestInlineShrink_TerminalGrowthThenPrint(t *testing.T) {
	// The resize leaves the old widget rows to be cleared by the next frame;
	// output printed before that frame must survive it.
	app, emu := newFloatTestApp(t, 14, 3, 14)
	grown := NewEmulatorTerminal(30, 20)
	for r := range 14 {
		grown.SetScreenRow(r, emu.ScreenRow(r))
	}
	grown.scrollback = emu.scrollback
	app.terminal, app.inlineSession.terminal = grown, grown
	app.Dispatch(ResizeEvent{Width: 30, Height: 20})
	app.PrintAboveln("line14")
	paintInline(app)
	if seen := grown.ScreenString(); !strings.Contains(seen, "line14") || strings.Count(seen, "widget0") != 1 {
		t.Errorf("want line14 and one widget\n%s", grown.DumpState())
	}
}

func TestPrintAboveElement_UnknownRowsScrollAway(t *testing.T) {
	// After a width change the rows above the widget are of unknown content.
	app, emu := newFloatTestApp(t, 14, 3, 14)
	app.invalidateInlineLayoutForWidthChange(app.inlineStartRow)
	el := New(WithDirection(Column))
	for i := range 3 {
		el.AddChild(New(WithText(fmt.Sprintf("line%d", 14+i))))
	}
	app.PrintAboveElement(el)
	paintInline(app)
	checkInline(t, app, emu, 11, "line16")
}

func TestInlineShrink_TerminalResizeKeepsPosition(t *testing.T) {
	type tc struct {
		newHeight int
		wantStart int
	}

	tests := map[string]tc{
		"taller":                  {newHeight: 20, wantStart: 6},
		"shorter with room":       {newHeight: 11, wantStart: 6},
		"too short for the start": {newHeight: 7, wantStart: 4},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			app, _ := newFloatTestApp(t, 14, 8, 14)
			app.SetInlineHeight(3)
			paintInline(app)
			app.Dispatch(ResizeEvent{Width: 30, Height: tt.newHeight})
			if app.inlineStartRow != tt.wantStart {
				t.Errorf("start row = %d, want %d", app.inlineStartRow, tt.wantStart)
			}
		})
	}
}

func TestInlineShrink_StreamClosedInAlternateScreen(t *testing.T) {
	app, emu := newFloatTestApp(t, 14, 8, 14)
	app.SetInlineHeight(3)
	w := app.StreamAbove()
	fmt.Fprint(w, "line14")
	runQueuedUpdates(app)
	paintInline(app)
	if err := app.EnterAlternateScreen(); err != nil {
		t.Fatal(err)
	}
	w.Close()
	runQueuedUpdates(app)
	if err := app.ExitAlternateScreen(); err != nil {
		t.Fatal(err)
	}
	w = app.StreamAbove()
	fmt.Fprint(w, "line15")
	runQueuedUpdates(app)
	paintInline(app)
	checkInline(t, app, emu, 8, "line15")
}

func TestInlineShrink_MixedOperations(t *testing.T) {
	const termHeight = 14
	for seed := range uint64(200) {
		rng := rand.New(rand.NewPCG(seed, 0))
		app, emu := newFloatTestApp(t, termHeight, 3, termHeight)
		start, height, lines := termHeight-3, 3, termHeight
		var ops []string
		for range 30 {
			switch rng.IntN(4) {
			case 0:
				height = 1 + rng.IntN(termHeight-1)
				start = min(start, termHeight-height)
				app.SetInlineHeight(height)
				ops = append(ops, fmt.Sprintf("height %d", height))
			case 1, 2:
				n := 1 + rng.IntN(4)
				var b strings.Builder
				for i := range n {
					fmt.Fprintf(&b, "line%d\n", lines+i)
				}
				if rng.IntN(2) == 0 {
					app.PrintAbove("%s", b.String())
				} else {
					w := app.StreamAbove()
					fmt.Fprint(w, strings.TrimSuffix(b.String(), "\n"))
					w.Close()
					runQueuedUpdates(app)
				}
				lines += n
				start = min(start+n, termHeight-height)
				ops = append(ops, fmt.Sprintf("print %d", n))
			case 3:
				paintInline(app)
				ops = append(ops, "paint")
			}
		}
		paintInline(app)
		checkInline(t, app, emu, start, fmt.Sprintf("line%d", lines-1))
		if t.Failed() {
			t.Fatalf("seed %d: %s", seed, strings.Join(ops, ", "))
		}
	}
}

func TestInlineGrow_AfterTerminalGrowth_ReusesBlankRows(t *testing.T) {
	// The taller terminal leaves blank rows between the history and the widget.
	app, emu := newFloatTestApp(t, 14, 3, 14)
	grown := NewEmulatorTerminal(30, 20)
	for r := range 14 {
		grown.SetScreenRow(r, emu.ScreenRow(r))
	}
	app.terminal, app.inlineSession.terminal = grown, grown
	app.Dispatch(ResizeEvent{Width: 30, Height: 20})
	paintInline(app)
	app.SetInlineHeight(9)
	paintInline(app)
	if got := grown.Scrollback(); len(got) != 0 {
		t.Errorf("history scrolled away with blank rows free: %q\n%s", got, grown.DumpState())
	}
	if got := grown.ScreenRow(10); got != "line13" {
		t.Errorf("row above widget = %q, want line13\n%s", got, grown.DumpState())
	}
}
