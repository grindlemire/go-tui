package tui

import (
	"fmt"
	"strings"
	"testing"
)

// newInlineTestApp creates an App configured for inline mode testing with an
// EmulatorTerminal. The app is NOT fully initialized via NewApp (which requires
// a real terminal) — instead we directly construct the App struct with the
// fields that SetInlineHeight, PrintAboveln, and the scroll helpers need.
func newInlineTestApp(termWidth, termHeight, inlineHeight int) (*App, *EmulatorTerminal) {
	emu := NewEmulatorTerminal(termWidth, termHeight)

	app := &App{
		terminal:       emu,
		inlineHeight:   inlineHeight,
		inlineStartRow: termHeight - inlineHeight,
		inlineLayout:   newInlineLayoutState(termHeight - inlineHeight),
		inlineSession:  newInlineSession(emu),
		buffer:         NewBuffer(termWidth, inlineHeight),
		focus:          newFocusManager(),
		reader:         NewMockEventReader(),
		inputEvents:    make(chan Event, 256),
		updates:        make(chan Event, 256),
		merged:         make(chan Event, 256),
		watcherQueue:   make(chan func(), 256),
		stopCh:         make(chan struct{}),
	}

	return app, emu
}

func runQueuedUpdates(a *App) {
	for {
		select {
		case ev := <-a.updates:
			a.Dispatch(ev)
		default:
			return
		}
	}
}

func newInlineStartupPolicyApp(termWidth, termHeight, inlineHeight int, mode InlineStartupMode) (*App, *EmulatorTerminal) {
	app, emu := newInlineTestApp(termWidth, termHeight, inlineHeight)
	app.inlineStartupMode = mode
	return app, emu
}

func TestInlineStartup_DefaultModeIsPreserveVisible(t *testing.T) {
	var app App
	if app.inlineStartupMode != InlineStartupPreserveVisible {
		t.Fatalf("default inlineStartupMode = %d, want %d",
			app.inlineStartupMode, InlineStartupPreserveVisible)
	}
}

func TestInlineStartup_DefaultMode_DoesNotClearVisibleViewport(t *testing.T) {
	app, emu := newInlineTestApp(40, 10, 3)

	for row := range 10 {
		emu.SetScreenRow(row, fmt.Sprintf("seed-%d", row))
	}

	// Leave inlineStartupMode unset (zero value). This should match preserve mode.
	app.applyInlineStartupPolicy(10)

	for row := range 10 {
		want := fmt.Sprintf("seed-%d", row)
		if got := emu.ScreenRow(row); got != want {
			t.Fatalf("row %d = %q, want %q\n%s", row, got, want, emu.DumpState())
		}
	}
}

func TestWithInlineStartupMode_ValidatesInput(t *testing.T) {
	app := &App{}
	if err := WithInlineStartupMode(InlineStartupSoftReset)(app); err != nil {
		t.Fatalf("expected valid mode to be accepted, got error: %v", err)
	}
	if app.inlineStartupMode != InlineStartupSoftReset {
		t.Fatalf("inlineStartupMode = %d, want %d", app.inlineStartupMode, InlineStartupSoftReset)
	}

	if err := WithInlineStartupMode(InlineStartupMode(999))(app); err == nil {
		t.Fatalf("expected invalid mode to return an error")
	}
}

func TestInlineStartup_PreserveVisible_UsesConservativeLayout(t *testing.T) {
	app, _ := newInlineStartupPolicyApp(40, 10, 3, InlineStartupPreserveVisible)

	app.applyInlineStartupPolicy(10)

	if app.inlineLayout.valid {
		t.Fatalf("preserve mode should leave inline layout invalid for conservative append behavior")
	}
}

func TestInlineStartup_PreserveVisible_AppendsDrainFromRowZero(t *testing.T) {
	app, emu := newInlineStartupPolicyApp(40, 10, 3, InlineStartupPreserveVisible)

	for row := 0; row < app.inlineStartRow; row++ {
		emu.SetScreenRow(row, fmt.Sprintf("old-%d", row))
	}

	app.applyInlineStartupPolicy(10)
	app.printAboveRaw("new-line\n")

	scrollback := emu.Scrollback()
	if len(scrollback) != 1 || scrollback[0] != "old-0" {
		t.Fatalf("scrollback = %v, want [old-0]\n%s", scrollback, emu.DumpState())
	}

	historyBottom := app.inlineStartRow - 1
	if got := emu.ScreenRow(historyBottom); got != "new-line" {
		t.Fatalf("bottom history row = %q, want %q\n%s", got, "new-line", emu.DumpState())
	}
}

func TestInlineStartup_FreshViewport_ClearsVisibleWithoutScrollbackWipe(t *testing.T) {
	app, emu := newInlineStartupPolicyApp(40, 10, 3, InlineStartupFreshViewport)

	for row := range 10 {
		emu.SetScreenRow(row, fmt.Sprintf("seed-%d", row))
	}

	app.applyInlineStartupPolicy(10)

	for row := range 10 {
		if got := emu.ScreenRow(row); got != "" {
			t.Fatalf("row %d = %q, want blank\n%s", row, got, emu.DumpState())
		}
	}
	if len(emu.Scrollback()) != 0 {
		t.Fatalf("fresh viewport should not push lines into scrollback, got %v\n%s",
			emu.Scrollback(), emu.DumpState())
	}
	if !app.inlineLayout.valid {
		t.Fatalf("fresh viewport should initialize inline layout as valid empty state")
	}
}

func TestInlineStartup_SoftReset_PushesViewportIntoScrollback(t *testing.T) {
	app, emu := newInlineStartupPolicyApp(40, 10, 3, InlineStartupSoftReset)

	for row := range 10 {
		emu.SetScreenRow(row, fmt.Sprintf("seed-%d", row))
	}

	app.applyInlineStartupPolicy(10)

	if got := len(emu.Scrollback()); got != 10 {
		t.Fatalf("scrollback lines = %d, want 10\n%s", got, emu.DumpState())
	}
	if emu.Scrollback()[0] != "seed-0" {
		t.Fatalf("first scrollback line = %q, want %q\n%s", emu.Scrollback()[0], "seed-0", emu.DumpState())
	}
	for row := range 10 {
		if got := emu.ScreenRow(row); got != "" {
			t.Fatalf("row %d = %q, want blank after soft reset\n%s", row, got, emu.DumpState())
		}
	}
	if !app.inlineLayout.valid {
		t.Fatalf("soft reset should initialize inline layout as valid empty state")
	}
}

func TestInlineStartup_FirstRenderIsFullRedraw(t *testing.T) {
	emu := NewEmulatorTerminal(40, 10)
	app := &App{
		terminal:          emu,
		inlineHeight:      3,
		inlineStartupMode: InlineStartupPreserveVisible,
	}

	app.setupInlineScreen(40, 10)

	if !app.needsFullRedraw {
		t.Fatalf("inline startup should force first frame full redraw")
	}
	if app.buffer == nil || app.buffer.Height() != 3 {
		t.Fatalf("buffer height = %d, want 3", app.buffer.Height())
	}
}

func TestSetInlineHeight_GrowingWithNoHistory_NoBlankScrollback(t *testing.T) {
	type tc struct {
		startHeight int
		endHeight   int
	}

	tests := map[string]tc{
		"grow by 1": {
			startHeight: 3,
			endHeight:   4,
		},
		"grow by 3": {
			startHeight: 3,
			endHeight:   6,
		},
		"grow by 10": {
			startHeight: 3,
			endHeight:   13,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			app, emu := newInlineTestApp(80, 24, tt.startHeight)

			app.SetInlineHeight(tt.endHeight)

			blankCount := emu.BlankScrollbackCount()
			if blankCount > 0 {
				t.Errorf("got %d blank lines in scrollback, want 0\n%s", blankCount, emu.DumpState())
			}

			totalScrollback := len(emu.Scrollback())
			if totalScrollback > 0 {
				t.Errorf("got %d total scrollback lines, want 0 (nothing should scroll when history is empty)\n%s",
					totalScrollback, emu.DumpState())
			}
		})
	}
}

func TestSetInlineHeight_GrowingWithHistory_ContentStaysVisible(t *testing.T) {
	type tc struct {
		historyLines []string
		growBy       int
	}

	tests := map[string]tc{
		"1 history line, grow by 1": {
			historyLines: []string{"hello"},
			growBy:       1,
		},
		"3 history lines, grow by 2": {
			historyLines: []string{"line1", "line2", "line3"},
			growBy:       2,
		},
		"2 history lines, grow by 5": {
			historyLines: []string{"line1", "line2"},
			growBy:       5,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			app, emu := newInlineTestApp(80, 24, 3)

			// Print history lines
			for _, line := range tt.historyLines {
				app.printAboveRaw(line + "\n")
			}
			emu.scrollback = nil

			app.SetInlineHeight(3 + tt.growBy)

			// No blank lines in scrollback
			blanks := emu.BlankScrollbackCount()
			if blanks > 0 {
				t.Errorf("got %d blank scrollback lines, want 0\n%s", blanks, emu.DumpState())
			}

			// Content should stay on screen (not be pushed to scrollback)
			// since there are plenty of blank rows to absorb the growth
			for _, line := range tt.historyLines {
				found := false
				for r := range 24 {
					if emu.ScreenRow(r) == line {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("content %q not found on screen after growth\n%s", line, emu.DumpState())
				}
			}
		})
	}
}

func TestSetInlineHeight_RepeatedGrowth_NoBlankAccumulation(t *testing.T) {
	// Simulates the actual bug: user types multiline content, textarea grows
	// from 3 → 4 → 5 → 6 → ... with no PrintAboveln calls in between.
	app, emu := newInlineTestApp(80, 24, 3)

	// Grow one row at a time, simulating textarea growth
	for h := 4; h <= 12; h++ {
		app.SetInlineHeight(h)
	}

	blanks := emu.BlankScrollbackCount()
	total := len(emu.Scrollback())

	if blanks > 0 {
		t.Errorf("after growing from 3→12 with no history: got %d blank scrollback lines, want 0\n%s",
			blanks, emu.DumpState())
	}
	if total > 0 {
		t.Errorf("after growing from 3→12 with no history: got %d total scrollback lines, want 0\n%s",
			total, emu.DumpState())
	}
}

func TestSetInlineHeight_GrowAfterPrintAboveln(t *testing.T) {
	// Print some content, then grow. Content should stay visible on screen
	// because there are plenty of blank rows to absorb the growth.
	app, emu := newInlineTestApp(80, 24, 3)

	app.printAboveRaw("You: hello\n")
	app.printAboveRaw("Bot: hi there\n")
	app.printAboveRaw("You: how are you?\n")
	emu.scrollback = nil

	app.SetInlineHeight(6)

	blanks := emu.BlankScrollbackCount()
	if blanks > 0 {
		t.Errorf("got %d blank scrollback lines, want 0\n%s", blanks, emu.DumpState())
	}

	// All content should remain visible on screen
	expected := []string{"You: hello", "Bot: hi there", "You: how are you?"}
	for _, line := range expected {
		found := false
		for r := range 24 {
			if emu.ScreenRow(r) == line {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("content %q not found on screen\n%s", line, emu.DumpState())
		}
	}
}

func TestSetInlineHeight_GrowMoreThanHistory(t *testing.T) {
	// Grow by more rows than there are history lines.
	// Content should stay visible (plenty of blank rows to absorb growth).
	app, emu := newInlineTestApp(80, 24, 3)

	app.printAboveRaw("only one line\n")
	emu.scrollback = nil

	app.SetInlineHeight(8)

	blanks := emu.BlankScrollbackCount()
	if blanks > 0 {
		t.Errorf("got %d blank scrollback lines, want 0\n%s", blanks, emu.DumpState())
	}

	// Content should remain on screen
	found := false
	for r := range 24 {
		if emu.ScreenRow(r) == "only one line" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("content not found on screen\n%s", emu.DumpState())
	}
}

func TestSetInlineHeight_GrowExceedsBlankSpace_ContentGoesToScrollback(t *testing.T) {
	// Small terminal (10 rows), widget starts at 3, leaving 7 history rows.
	// Fill history completely (7 content rows), then grow by 3.
	// blankRows = 0, so all 3 must come from scrolling content to scrollback.
	app, emu := newInlineTestApp(80, 10, 3)

	// Fill history area completely: 7 rows
	for i := range 7 {
		app.printAboveRaw(fmt.Sprintf("line%d\n", i))
	}
	emu.scrollback = nil

	// Grow by 3 — no blank rows available, content must scroll
	app.SetInlineHeight(6)

	blanks := emu.BlankScrollbackCount()
	if blanks > 0 {
		t.Errorf("got %d blank scrollback lines, want 0\n%s", blanks, emu.DumpState())
	}

	// 3 oldest content lines should be in scrollback
	nonBlank := emu.NonBlankScrollback()
	if len(nonBlank) != 3 {
		t.Errorf("got %d non-blank scrollback lines, want 3\n  got: %v\n%s",
			len(nonBlank), nonBlank, emu.DumpState())
	}
}

func TestSetInlineHeight_ShrinkThenGrow_NoBlankScrollback(t *testing.T) {
	// Widget grows, user submits (widget shrinks), user types again (grows).
	// The shrink+grow cycle should not introduce blank lines.
	app, emu := newInlineTestApp(80, 24, 3)

	// Phase 1: grow with no history
	app.SetInlineHeight(6)

	// Phase 2: user submits — print content, then shrink
	app.printAboveRaw("You: hello world\n")
	app.SetInlineHeight(3)

	// Phase 3: user starts typing again — grow
	emu.scrollback = nil // reset for this phase
	app.SetInlineHeight(6)

	blanks := emu.BlankScrollbackCount()
	if blanks > 0 {
		t.Errorf("grow after shrink: got %d blank scrollback lines, want 0\n%s",
			blanks, emu.DumpState())
	}
}

func TestSetInlineHeight_MultilineSubmitShrinkThenGrow_NoBlankScrollback(t *testing.T) {
	// Simulates inline chat behavior with a multi-line submit:
	// 1) input grows while typing
	// 2) submit prints multiple lines above the widget
	// 3) input clears (shrink)
	// 4) typing starts again (grow)
	//
	// Growth after this cycle must not add blank scrollback rows.
	app, emu := newInlineTestApp(80, 24, 3)

	// Phase 1: grow while composing multi-line input
	app.SetInlineHeight(6)

	// Phase 2: submit multi-line content (single print call with embedded newlines)
	app.printAboveRaw("You: first line\nsecond line\nthird line\n")

	// Phase 3: input clears, widget shrinks
	app.SetInlineHeight(3)

	// Phase 4: user starts typing again, widget grows
	emu.scrollback = nil // isolate this phase
	app.SetInlineHeight(6)

	blanks := emu.BlankScrollbackCount()
	if blanks > 0 {
		t.Errorf("multiline submit grow-after-shrink: got %d blank scrollback lines, want 0\n%s",
			blanks, emu.DumpState())
	}
}

func TestSetInlineHeight_SubmitThenShrink_DoesNotSplitMultilineMessage(t *testing.T) {
	// Reproduces the "blank block inserted inside one submitted multiline message":
	// 1) input grows tall while composing
	// 2) submit prints many lines with small history area
	// 3) input clears and shrinks
	//
	// The submitted message lines should remain contiguous in terminal chronology.
	app, emu := newInlineTestApp(80, 24, 3)

	// Grow to a tall widget (small history area)
	app.SetInlineHeight(21) // history area is only 3 rows

	lines := make([]string, 0, 20)
	for i := range 20 {
		lines = append(lines, fmt.Sprintf("M2-%02d", i))
	}
	app.printAboveRaw(strings.Join(lines, "\n") + "\n")

	// Simulate submit clear -> shrink
	app.SetInlineHeight(3)

	// Build terminal chronology: scrollback followed by visible history rows.
	chronology := append([]string{}, emu.Scrollback()...)
	for r := 0; r < app.inlineStartRow; r++ {
		chronology = append(chronology, emu.ScreenRow(r))
	}

	// Locate each submitted line in chronology.
	pos := make([]int, len(lines))
	for i, want := range lines {
		found := -1
		for j, got := range chronology {
			if got == want {
				found = j
				break
			}
		}
		if found == -1 {
			t.Fatalf("submitted line %q not found in chronology\n%s", want, emu.DumpState())
		}
		pos[i] = found
	}

	// Ensure no blank rows split the submitted sequence.
	for i := 1; i < len(pos); i++ {
		for j := pos[i-1] + 1; j < pos[i]; j++ {
			if chronology[j] == "" {
				t.Fatalf("blank line split submitted message between %q and %q\n%s",
					lines[i-1], lines[i], emu.DumpState())
			}
		}
	}
}

func TestSetInlineHeight_SubmitShrinkThenAppend_KeepsChronology(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	app.SetInlineHeight(21) // tiny history area while composing
	app.printAboveRaw("L1\nL2\nL3\nL4\nL5\n")
	app.SetInlineHeight(3) // clear submit -> shrink
	app.printAboveRaw("AFTER\n")

	chronology := append([]string{}, emu.Scrollback()...)
	for r := 0; r < app.inlineStartRow; r++ {
		chronology = append(chronology, emu.ScreenRow(r))
	}

	lastL5 := -1
	after := -1
	for i, line := range chronology {
		if line == "L5" {
			lastL5 = i
		}
		if line == "AFTER" {
			after = i
		}
	}

	if lastL5 == -1 || after == -1 {
		t.Fatalf("expected L5 and AFTER in chronology\n%s", emu.DumpState())
	}
	if after <= lastL5 {
		t.Fatalf("AFTER should come after L5 in chronology\n%s", emu.DumpState())
	}
}

func TestSetInlineHeight_GrowAfterShrink_ReusesBlankRows(t *testing.T) {
	// A dropdown opening and closing must not push more history away each time.
	app, emu := newInlineTestApp(30, 14, 3)
	for i := range 14 {
		app.printAboveRaw(fmt.Sprintf("line%d\n", i))
	}
	app.SetInlineHeight(6)
	scrolled := len(emu.Scrollback())

	for range 3 {
		app.SetInlineHeight(3)
		app.SetInlineHeight(6)
	}
	if got := len(emu.Scrollback()); got != scrolled {
		t.Errorf("scrollback grew from %d to %d rows\n%s", scrolled, got, emu.DumpState())
	}

	// Growing past the blank rows scrolls only the difference.
	app.SetInlineHeight(3)
	app.SetInlineHeight(8)
	if got := len(emu.Scrollback()); got != scrolled+2 {
		t.Errorf("scrollback = %d rows, want %d\n%s", got, scrolled+2, emu.DumpState())
	}
	if got := emu.ScreenRow(app.inlineStartRow - 1); got != "line13" {
		t.Errorf("row above widget = %q, want line13\n%s", got, emu.DumpState())
	}
}

func TestSetInlineHeight_GrowAfterWidthChange_KeepsHistory(t *testing.T) {
	app, emu := newInlineTestApp(30, 14, 3)
	for i := range 14 {
		app.printAboveRaw(fmt.Sprintf("line%d\n", i))
	}
	app.invalidateInlineLayoutForWidthChange(app.inlineStartRow)
	app.SetInlineHeight(6)
	app.MarkDirty()
	app.Render()

	seen := emu.ScrollbackString() + "\n" + emu.ScreenString()
	for i := range 14 {
		if want := fmt.Sprintf("line%d", i); !strings.Contains(seen, want) {
			t.Errorf("%s was painted over\n%s", want, emu.DumpState())
		}
	}
}

func TestSetInlineHeight_InlineHeightAndStartRowCorrect(t *testing.T) {
	type tc struct {
		termHeight  int
		startHeight int
		newHeight   int
		wantHeight  int
		wantStart   int
	}

	tests := map[string]tc{
		"grow": {
			termHeight:  24,
			startHeight: 3,
			newHeight:   5,
			wantHeight:  5,
			wantStart:   19,
		},
		"shrink": {
			termHeight:  24,
			startHeight: 5,
			newHeight:   3,
			wantHeight:  3,
			wantStart:   19,
		},
		"cap to terminal height": {
			termHeight:  10,
			startHeight: 3,
			newHeight:   15,
			wantHeight:  10,
			wantStart:   0,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			app, _ := newInlineTestApp(80, tt.termHeight, tt.startHeight)

			app.SetInlineHeight(tt.newHeight)

			if app.inlineHeight != tt.wantHeight {
				t.Errorf("inlineHeight = %d, want %d", app.inlineHeight, tt.wantHeight)
			}
			if app.inlineStartRow != tt.wantStart {
				t.Errorf("inlineStartRow = %d, want %d", app.inlineStartRow, tt.wantStart)
			}
		})
	}
}

func TestSetInlineHeight_NoChangeIsNoop(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 5)

	app.SetInlineHeight(5) // same height

	if len(emu.Scrollback()) > 0 {
		t.Errorf("no-change call should not produce scrollback\n%s", emu.DumpState())
	}
}

func TestPrintAboveRaw_AddsToScreen(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	app.printAboveRaw("hello world\n")

	// The text should appear on the screen in the history area
	// (the row just above the widget)
	historyBottom := app.inlineStartRow - 1
	row := emu.ScreenRow(historyBottom)
	if row != "hello world" {
		t.Errorf("history row = %q, want %q\n%s", row, "hello world", emu.DumpState())
	}
}

func TestPrintAboveRaw_HardWrapUsesVisualRows(t *testing.T) {
	app, emu := newInlineTestApp(5, 10, 3)

	app.printAboveRaw("abcdefghij\n")

	if got := emu.ScreenRow(5); got != "abcde" {
		t.Fatalf("row 5 = %q, want %q\n%s", got, "abcde", emu.DumpState())
	}
	if got := emu.ScreenRow(6); got != "fghij" {
		t.Fatalf("row 6 = %q, want %q\n%s", got, "fghij", emu.DumpState())
	}
}

func TestPrintAboveRaw_WideRuneWrapUsesRuneWidth(t *testing.T) {
	app, emu := newInlineTestApp(4, 10, 3)

	app.printAboveRaw("ab好cd\n")

	if got := emu.ScreenRow(6); got != "cd" {
		t.Fatalf("row 6 = %q, want %q\n%s", got, "cd", emu.DumpState())
	}
	if app.inlineLayout.visibleRows != 2 {
		t.Fatalf("visibleRows = %d, want 2", app.inlineLayout.visibleRows)
	}
}

func TestPrintAboveRaw_SanitizesANSISequences(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	app.printAboveRaw("safe \x1b[31mRED\x1b[0m text\n")

	historyBottom := app.inlineStartRow - 1
	if got := emu.ScreenRow(historyBottom); got != "safe RED text" {
		t.Fatalf("history row = %q, want %q\n%s", got, "safe RED text", emu.DumpState())
	}
}

func TestPrintAbove_SyncAndQueuedOrdering(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	app.PrintAboveln("sync-1")
	if got := emu.ScreenRow(app.inlineStartRow - 1); got != "sync-1" {
		t.Fatalf("bottom history row = %q, want %q before queued flush\n%s",
			got, "sync-1", emu.DumpState())
	}

	app.QueuePrintAboveln("queued-2")
	runQueuedUpdates(app)

	if got := emu.ScreenRow(app.inlineStartRow - 2); got != "sync-1" {
		t.Fatalf("row above bottom = %q, want %q\n%s", got, "sync-1", emu.DumpState())
	}
	if got := emu.ScreenRow(app.inlineStartRow - 1); got != "queued-2" {
		t.Fatalf("bottom history row = %q, want %q\n%s", got, "queued-2", emu.DumpState())
	}
}

func TestPrintAbove_AsyncAliasQueues(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	app.PrintAbovelnAsync("alias-async")
	runQueuedUpdates(app)

	if got := emu.ScreenRow(app.inlineStartRow - 1); got != "alias-async" {
		t.Fatalf("bottom history row = %q, want %q\n%s", got, "alias-async", emu.DumpState())
	}
}

func TestPrintAboveRaw_TracksVisibleRows(t *testing.T) {
	type tc struct {
		prints    []string
		wantCount int
	}

	tests := map[string]tc{
		"single line": {
			prints:    []string{"hello\n"},
			wantCount: 1,
		},
		"three lines": {
			prints:    []string{"a\n", "b\n", "c\n"},
			wantCount: 3,
		},
		"no trailing newline": {
			prints:    []string{"no newline"},
			wantCount: 1,
		},
		"multi-line content": {
			prints:    []string{"line1\nline2\n"},
			wantCount: 2,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			app, _ := newInlineTestApp(80, 24, 3)

			for _, content := range tt.prints {
				app.printAboveRaw(content)
			}

			if app.inlineLayout.visibleRows != tt.wantCount {
				t.Errorf("visibleRows = %d, want %d", app.inlineLayout.visibleRows, tt.wantCount)
			}
		})
	}
}

func TestSetInlineHeight_VisibleRowsCapped(t *testing.T) {
	app, _ := newInlineTestApp(80, 24, 3)

	for i := range 30 {
		app.printAboveRaw(fmt.Sprintf("line %d\n", i))
	}

	if app.inlineLayout.visibleRows > app.inlineStartRow {
		t.Errorf("visibleRows = %d, exceeds inlineStartRow = %d",
			app.inlineLayout.visibleRows, app.inlineStartRow)
	}
}

func TestEmulatorTerminal_ScrollRegionUp(t *testing.T) {
	// Verify the emulator correctly implements scroll region behavior
	emu := NewEmulatorTerminal(20, 5)

	// Set up some content
	emu.SetScreenRow(0, "row0")
	emu.SetScreenRow(1, "row1")
	emu.SetScreenRow(2, "row2")
	emu.SetScreenRow(3, "row3")
	emu.SetScreenRow(4, "row4")

	// Set scroll region to ANSI rows 1-4 (0-indexed rows 0-3), then scroll once.
	emu.WriteDirect([]byte("\033[1;4r")) // scroll region rows 1-4 (ANSI 1-indexed)
	emu.WriteDirect([]byte("\033[4;1H")) // cursor to row 4 (ANSI 1-indexed) = row 3 (0-indexed)
	emu.WriteDirect([]byte("\n"))        // scroll within region

	// The scroll moves row 0 to scrollback, rows 1-3 shift up, and row 3 becomes blank.
	if emu.ScreenRow(0) != "row1" {
		t.Errorf("row 0 = %q, want %q", emu.ScreenRow(0), "row1")
	}
	if emu.ScreenRow(1) != "row2" {
		t.Errorf("row 1 = %q, want %q", emu.ScreenRow(1), "row2")
	}
	if emu.ScreenRow(2) != "row3" {
		t.Errorf("row 2 = %q, want %q", emu.ScreenRow(2), "row3")
	}
	if emu.ScreenRow(3) != "" {
		t.Errorf("row 3 = %q, want blank", emu.ScreenRow(3))
	}
	// Row 4 should be untouched
	if emu.ScreenRow(4) != "row4" {
		t.Errorf("row 4 = %q, want %q (should be untouched)", emu.ScreenRow(4), "row4")
	}

	// Scrollback should contain the top row
	sb := emu.Scrollback()
	if len(sb) != 1 || sb[0] != "row0" {
		t.Errorf("scrollback = %v, want [row0]", sb)
	}
}

func TestEmulatorTerminal_ReverseIndex(t *testing.T) {
	emu := NewEmulatorTerminal(20, 5)

	emu.SetScreenRow(0, "row0")
	emu.SetScreenRow(1, "row1")
	emu.SetScreenRow(2, "row2")
	emu.SetScreenRow(3, "row3")
	emu.SetScreenRow(4, "row4")

	// Cursor at top of screen, reverse index inserts blank at top
	emu.WriteDirect([]byte("\033[1;1H")) // cursor to row 1, col 1 (ANSI)
	emu.WriteDirect([]byte("\033M"))     // reverse index

	if emu.ScreenRow(0) != "" {
		t.Errorf("row 0 = %q, want blank", emu.ScreenRow(0))
	}
	if emu.ScreenRow(1) != "row0" {
		t.Errorf("row 1 = %q, want %q", emu.ScreenRow(1), "row0")
	}
	if emu.ScreenRow(2) != "row1" {
		t.Errorf("row 2 = %q, want %q", emu.ScreenRow(2), "row1")
	}
	if emu.ScreenRow(3) != "row2" {
		t.Errorf("row 3 = %q, want %q", emu.ScreenRow(3), "row2")
	}
	// Row 4 had "row3" pushed into it, "row4" fell off
	if emu.ScreenRow(4) != "row3" {
		t.Errorf("row 4 = %q, want %q", emu.ScreenRow(4), "row3")
	}

	// Nothing should go to scrollback (reverse index drops the bottom)
	if len(emu.Scrollback()) > 0 {
		t.Errorf("scrollback = %v, want empty (reverse index drops bottom)", emu.Scrollback())
	}
}

func TestInlineSession_AppendBytes_PlainText(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	app.inlineSession.appendBytes(&app.inlineLayout, app.inlineStartRow, 80, []byte("hello"))

	// Partial line should appear on the bottom history row.
	historyBottom := app.inlineStartRow - 1
	got := emu.ScreenRow(historyBottom)
	if got != "hello" {
		t.Fatalf("history row = %q, want %q\n%s", got, "hello", emu.DumpState())
	}
	// Not finalized yet — visibleRows should reflect the partial occupying a row.
	if app.inlineSession.partialCol != 5 {
		t.Fatalf("partialCol = %d, want 5", app.inlineSession.partialCol)
	}
}

func TestInlineSession_AppendBytes_NewlineFinalizes(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	app.inlineSession.appendBytes(&app.inlineLayout, app.inlineStartRow, 80, []byte("line1\n"))

	historyBottom := app.inlineStartRow - 1
	got := emu.ScreenRow(historyBottom)
	if got != "line1" {
		t.Fatalf("history row = %q, want %q\n%s", got, "line1", emu.DumpState())
	}
	if app.inlineSession.partialCol != 0 {
		t.Fatalf("partialCol = %d, want 0 after newline", app.inlineSession.partialCol)
	}
	if len(app.inlineSession.partialLine) != 0 {
		t.Fatalf("partialLine = %q, want empty after newline", app.inlineSession.partialLine)
	}
}

func TestInlineSession_AppendBytes_IncrementalWrites(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	app.inlineSession.appendBytes(&app.inlineLayout, app.inlineStartRow, 80, []byte("hel"))
	app.inlineSession.appendBytes(&app.inlineLayout, app.inlineStartRow, 80, []byte("lo"))

	historyBottom := app.inlineStartRow - 1
	got := emu.ScreenRow(historyBottom)
	if got != "hello" {
		t.Fatalf("history row = %q, want %q\n%s", got, "hello", emu.DumpState())
	}
}

func TestInlineSession_AppendBytes_WrapsAtWidth(t *testing.T) {
	app, emu := newInlineTestApp(5, 10, 3)

	app.inlineSession.appendBytes(&app.inlineLayout, app.inlineStartRow, 5, []byte("abcdefgh"))

	// "abcde" should be finalized as row, "fgh" is partial on next row.
	// historyCapacity = 7, content starts at row 5 (scrolled up from 6).
	if got := emu.ScreenRow(5); got != "abcde" {
		t.Fatalf("row 5 = %q, want %q\n%s", got, "abcde", emu.DumpState())
	}
	if got := emu.ScreenRow(6); got != "fgh" {
		t.Fatalf("row 6 = %q, want %q\n%s", got, "fgh", emu.DumpState())
	}
	if app.inlineSession.partialCol != 3 {
		t.Fatalf("partialCol = %d, want 3", app.inlineSession.partialCol)
	}
}

func TestInlineSession_AppendBytes_ANSIPreserved(t *testing.T) {
	app, _ := newInlineTestApp(80, 24, 3)

	app.inlineSession.appendBytes(&app.inlineLayout, app.inlineStartRow, 80, []byte("\x1b[31mred\x1b[0m"))

	// ANSI escapes don't count toward column width.
	if app.inlineSession.partialCol != 3 {
		t.Fatalf("partialCol = %d, want 3 (ANSI shouldn't count)", app.inlineSession.partialCol)
	}
}

func TestInlineSession_FinalizePartial(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	app.inlineSession.appendBytes(&app.inlineLayout, app.inlineStartRow, 80, []byte("partial"))
	app.inlineSession.finalizePartial(&app.inlineLayout)

	historyBottom := app.inlineStartRow - 1
	got := emu.ScreenRow(historyBottom)
	if got != "partial" {
		t.Fatalf("history row = %q, want %q\n%s", got, "partial", emu.DumpState())
	}
	if app.inlineSession.partialCol != 0 {
		t.Fatalf("partialCol = %d, want 0 after finalize", app.inlineSession.partialCol)
	}
	if app.inlineLayout.visibleRows != 1 {
		t.Fatalf("visibleRows = %d, want 1", app.inlineLayout.visibleRows)
	}
}

func TestInlineSession_FinalizePartial_EmptyNoop(t *testing.T) {
	app, _ := newInlineTestApp(80, 24, 3)

	// Finalizing with no partial data should be a no-op.
	app.inlineSession.finalizePartial(&app.inlineLayout)

	if app.inlineLayout.visibleRows != 0 {
		t.Fatalf("visibleRows = %d, want 0", app.inlineLayout.visibleRows)
	}
}

func TestStreamAbove_ReturnsWriter(t *testing.T) {
	app, _ := newInlineTestApp(80, 24, 3)

	w := app.StreamAbove()
	if w == nil {
		t.Fatal("StreamAbove returned nil")
	}
	_ = w.Close()
}

func TestStreamAbove_NopWhenNotInline(t *testing.T) {
	app := &App{
		inlineHeight: 0,
		merged:       make(chan Event, 256),
		watcherQueue: make(chan func(), 256),
		stopCh:       make(chan struct{}),
	}

	w := app.StreamAbove()
	n, err := w.Write([]byte("test"))
	if err != nil {
		t.Fatalf("nop writer Write error: %v", err)
	}
	if n != 4 {
		t.Fatalf("nop writer Write n = %d, want 4", n)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("nop writer Close error: %v", err)
	}
}

func TestStreamAbove_SecondCallFinalizesPrevious(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	w1 := app.StreamAbove()
	fmt.Fprint(w1, "from-w1")
	runQueuedUpdates(app)

	_ = app.StreamAbove()
	runQueuedUpdates(app)

	// w1's partial should have been finalized as a permanent row.
	historyBottom := app.inlineStartRow - 1
	got := emu.ScreenRow(historyBottom)
	if got != "from-w1" {
		t.Fatalf("history row = %q, want %q\n%s", got, "from-w1", emu.DumpState())
	}
	if app.inlineLayout.visibleRows != 1 {
		t.Fatalf("visibleRows = %d, want 1 (finalized)", app.inlineLayout.visibleRows)
	}
}

func TestStreamAbove_PrintAboveFinalizesPartial(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	w := app.StreamAbove()
	fmt.Fprint(w, "partial")
	runQueuedUpdates(app)

	app.PrintAboveln("full-line")
	_ = w.Close()
	runQueuedUpdates(app)

	// "partial" should be finalized, then "full-line" appended after it.
	if got := emu.ScreenRow(app.inlineStartRow - 2); got != "partial" {
		t.Fatalf("row -2 = %q, want %q\n%s", got, "partial", emu.DumpState())
	}
	if got := emu.ScreenRow(app.inlineStartRow - 1); got != "full-line" {
		t.Fatalf("row -1 = %q, want %q\n%s", got, "full-line", emu.DumpState())
	}
}

func TestStreamAbove_PrintAboveStyledFinalizesPartial(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	w := app.StreamAbove()
	fmt.Fprint(w, "partial")
	runQueuedUpdates(app)

	app.printAboveStyledRaw("\x1b[31mcolored\x1b[0m\n")
	_ = w.Close()
	runQueuedUpdates(app)

	// "partial" should be finalized first.
	if app.inlineLayout.visibleRows < 2 {
		t.Fatalf("visibleRows = %d, want >= 2", app.inlineLayout.visibleRows)
	}
	// Verify the partial is still there.
	if got := emu.ScreenRow(app.inlineStartRow - 2); got != "partial" {
		t.Fatalf("row -2 = %q, want %q\n%s", got, "partial", emu.DumpState())
	}
}

func TestStreamAbove_EndToEnd(t *testing.T) {
	app, emu := newInlineTestApp(20, 10, 3)

	// Stream some tokens.
	w := app.StreamAbove()
	tokens := []string{"Hello", " ", "world", "!"}
	for _, tok := range tokens {
		fmt.Fprint(w, tok)
		runQueuedUpdates(app)
	}

	// Partial line visible.
	historyBottom := app.inlineStartRow - 1
	got := emu.ScreenRow(historyBottom)
	if got != "Hello world!" {
		t.Fatalf("partial = %q, want %q\n%s", got, "Hello world!", emu.DumpState())
	}

	// Newline finalizes, start new line.
	fmt.Fprint(w, "\nSecond line")
	runQueuedUpdates(app)

	if got := emu.ScreenRow(historyBottom - 1); got != "Hello world!" {
		t.Fatalf("finalized row = %q, want %q\n%s", got, "Hello world!", emu.DumpState())
	}
	if got := emu.ScreenRow(historyBottom); got != "Second line" {
		t.Fatalf("new partial = %q, want %q\n%s", got, "Second line", emu.DumpState())
	}

	// Close finalizes the second line.
	w.Close()
	runQueuedUpdates(app)

	if app.inlineLayout.visibleRows != 2 {
		t.Fatalf("visibleRows = %d, want 2", app.inlineLayout.visibleRows)
	}
}

func TestStreamAbove_WrapsLongStream(t *testing.T) {
	app, emu := newInlineTestApp(5, 10, 3)

	w := app.StreamAbove()
	// Write 12 chars into a 5-wide terminal. Should wrap into 3 rows:
	// "abcde" (committed), "fghij" (committed), "kl" (partial).
	fmt.Fprint(w, "abcdefghijkl")
	runQueuedUpdates(app)

	// historyCapacity = 7. With 3 rows, content starts at row 4.
	if got := emu.ScreenRow(4); got != "abcde" {
		t.Fatalf("row 4 = %q, want %q\n%s", got, "abcde", emu.DumpState())
	}
	if got := emu.ScreenRow(5); got != "fghij" {
		t.Fatalf("row 5 = %q, want %q\n%s", got, "fghij", emu.DumpState())
	}
	if got := emu.ScreenRow(6); got != "kl" {
		t.Fatalf("row 6 = %q, want %q\n%s", got, "kl", emu.DumpState())
	}
	if app.inlineSession.partialCol != 2 {
		t.Fatalf("partialCol = %d, want 2", app.inlineSession.partialCol)
	}

	w.Close()
	runQueuedUpdates(app)
}

func TestEmulatorTerminal_EraseLine(t *testing.T) {
	emu := NewEmulatorTerminal(10, 3)

	emu.SetScreenRow(0, "0123456789")
	emu.SetScreenRow(1, "abcdefghij")

	// Move to row 1 (ANSI row 2) and clear entire line
	emu.WriteDirect([]byte("\033[2;1H\033[2K"))

	if emu.ScreenRow(0) != "0123456789" {
		t.Errorf("row 0 = %q, want unchanged", emu.ScreenRow(0))
	}
	if emu.ScreenRow(1) != "" {
		t.Errorf("row 1 = %q, want blank", emu.ScreenRow(1))
	}
}

func TestPrintAboveElement_InsertsRenderedRows(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	el := New(WithText("hello world"))
	app.PrintAboveElement(el)

	// The element renders as 1 row of text. Should appear above the widget.
	row := emu.ScreenRow(app.inlineStartRow - 1)
	if row != "hello world" {
		t.Fatalf("row = %q, want %q\n%s", row, "hello world", emu.DumpState())
	}
}

func TestPrintAboveElement_NoopOutsideInlineMode(t *testing.T) {
	// Full-screen app (inlineHeight == 0).
	app := &App{
		terminal:     NewEmulatorTerminal(80, 24),
		buffer:       NewBuffer(80, 24),
		focus:        newFocusManager(),
		reader:       NewMockEventReader(),
		merged:       make(chan Event, 256),
		watcherQueue: make(chan func(), 256),
		stopCh:       make(chan struct{}),
	}

	// Should not panic.
	el := New(WithText("hello"))
	app.PrintAboveElement(el)
}

func TestPrintAboveElement_EmptyElement(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	initialRows := app.inlineLayout.visibleRows
	app.PrintAboveElement(New())

	if app.inlineLayout.visibleRows != initialRows {
		t.Fatalf("visibleRows changed from %d to %d for empty element",
			initialRows, app.inlineLayout.visibleRows)
	}
	_ = emu
}

func TestPrintAboveElement_WithBorder(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	el := New(WithText("hi"), WithBorder(BorderSingle))
	app.PrintAboveElement(el)

	// Bordered element is 3 rows tall. Check that all rows are present.
	if app.inlineLayout.visibleRows < 3 {
		t.Fatalf("visibleRows = %d, want >= 3\n%s",
			app.inlineLayout.visibleRows, emu.DumpState())
	}

	// Top border row should be non-empty.
	topRow := emu.ScreenRow(app.inlineStartRow - 3)
	if topRow == "" {
		t.Fatalf("top border row is empty\n%s", emu.DumpState())
	}
}

func TestPrintAboveElement_FinalizesPartialLine(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	// Start streaming and write a partial line.
	w := app.StreamAbove()
	fmt.Fprint(w, "partial")
	runQueuedUpdates(app)

	// Insert an element. Should finalize the partial first.
	el := New(WithText("element"))
	app.PrintAboveElement(el)

	// Both the partial and the element should be in the scrollback.
	if app.inlineLayout.visibleRows < 2 {
		t.Fatalf("visibleRows = %d, want >= 2\n%s",
			app.inlineLayout.visibleRows, emu.DumpState())
	}
	_ = w
}

func TestQueuePrintAboveElement(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	el := New(WithText("queued"))
	app.QueuePrintAboveElement(el)
	runQueuedUpdates(app)

	row := emu.ScreenRow(app.inlineStartRow - 1)
	if row != "queued" {
		t.Fatalf("row = %q, want %q\n%s", row, "queued", emu.DumpState())
	}
}

func TestStreamWriter_WriteElement(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	w := app.StreamAbove()
	fmt.Fprint(w, "before\n")
	runQueuedUpdates(app)

	el := New(WithText("element row"))
	w.WriteElement(el)
	runQueuedUpdates(app)

	fmt.Fprint(w, "after\n")
	runQueuedUpdates(app)
	w.Close()
	runQueuedUpdates(app)

	// All three should be visible: "before", "element row", "after".
	if app.inlineLayout.visibleRows < 3 {
		t.Fatalf("visibleRows = %d, want >= 3\n%s",
			app.inlineLayout.visibleRows, emu.DumpState())
	}
}

func TestStreamWriter_WriteElement_NopMode(t *testing.T) {
	// Full-screen app — StreamAbove returns nop writer.
	app := &App{
		terminal:     NewEmulatorTerminal(80, 24),
		buffer:       NewBuffer(80, 24),
		focus:        newFocusManager(),
		reader:       NewMockEventReader(),
		merged:       make(chan Event, 256),
		watcherQueue: make(chan func(), 256),
		stopCh:       make(chan struct{}),
	}

	w := app.StreamAbove()
	// Should not panic in nop mode.
	w.WriteElement(New(WithText("ignored")))
}

func TestStreamWriter_WriteElement_ResetsColumn(t *testing.T) {
	app, _ := newInlineTestApp(80, 24, 3)

	w := app.StreamAbove()
	// Advance column via WriteStyled.
	w.WriteStyled("advance", NewStyle())
	if w.col == 0 {
		t.Fatalf("col should be non-zero after WriteStyled")
	}

	w.WriteElement(New(WithText("el")))
	runQueuedUpdates(app)

	if w.col != 0 {
		t.Fatalf("col = %d after WriteElement, want 0", w.col)
	}
	w.Close()
	runQueuedUpdates(app)
}

func TestPrintAboveElement_Table(t *testing.T) {
	app, emu := newInlineTestApp(80, 24, 3)

	// Build a simple 2-column, 1-row table with border.
	table := New(WithTag("table"), WithBorder(BorderSingle))
	tr := New(WithTag("tr"))
	td1 := New(WithTag("td"), WithText("Name"))
	td2 := New(WithTag("td"), WithText("Value"))
	tr.AddChild(td1, td2)
	table.AddChild(tr)

	app.PrintAboveElement(table)

	// Table should produce multiple rows (border + header).
	if app.inlineLayout.visibleRows < 3 {
		t.Fatalf("visibleRows = %d, want >= 3 for a bordered table\n%s",
			app.inlineLayout.visibleRows, emu.DumpState())
	}
}
