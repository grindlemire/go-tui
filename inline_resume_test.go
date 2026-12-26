//go:build !windows

package tui

import (
	"strings"
	"testing"
)

func TestInlineResume_OutputKeepsShellRows(t *testing.T) {
	app, emu := newFloatTestApp(t, 14, 8, 14)
	app.SetInlineHeight(3)
	paintInline(app)

	// The shell prints where the widget was while the app is stopped.
	app.suspendTerminal()
	emu.SetScreenRow(6, "[1]+ Stopped")
	emu.SetScreenRow(7, "$ fg")
	app.resumeTerminal()
	paintInline(app)
	app.PrintAboveln("line14")
	paintInline(app)

	seen := strings.Join(emu.Scrollback(), "\n") + "\n" + emu.ScreenString()
	for _, want := range []string{"line13", "[1]+ Stopped", "$ fg", "line14", "widget2"} {
		if !strings.Contains(seen, want) {
			t.Errorf("%q was lost\n%s", want, emu.DumpState())
		}
	}
	if app.inlineStartRow != 11 {
		t.Errorf("start row = %d, want 11", app.inlineStartRow)
	}
}
