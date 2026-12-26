package tui

import (
	"reflect"
	"strings"
	"testing"
)

type pasteProbe struct {
	consume bool
	pastes  []string
	keys    []KeyEvent
}

func (p *pasteProbe) Render(app *App) *Element { return New() }

func (p *pasteProbe) HandlePaste(e PasteEvent) bool {
	p.pastes = append(p.pastes, e.Text)
	return p.consume
}

func (p *pasteProbe) KeyMap() KeyMap {
	return KeyMap{On(AnyKey, func(ke KeyEvent) {
		ke.app = nil
		p.keys = append(p.keys, ke)
	})}
}

// pasteHost mounts one child beside its own bindings.
type pasteHost struct {
	pasteProbe
	child Component
}

func (h *pasteHost) Render(app *App) *Element {
	root := New(WithDirection(Column))
	root.AddChild(app.Mount(h, 0, func() Component { return h.child }))
	return root
}

func newPasteTestApp(root Component) *App {
	app := &App{
		terminal: NewMockTerminal(40, 10),
		buffer:   NewBuffer(40, 10),
		focus:    newFocusManager(),
		stopCh:   make(chan struct{}),
		mounts:   newMountState(),
		batch:    newBatchContext(),
	}
	app.SetRootComponent(root)
	app.Render()
	return app
}

func TestDispatchPaste_FocusedWidgets(t *testing.T) {
	type tc struct {
		text         string
		wantInput    string
		wantTextArea string
	}

	tests := map[string]tc{
		"plain":            {text: "hello", wantInput: "hello", wantTextArea: "hello"},
		"newlines":         {text: "one\ntwo\n", wantInput: "one two", wantTextArea: "one\ntwo\n"},
		"tabs":             {text: "a\tb", wantInput: "a b", wantTextArea: "a    b"},
		"blank line":       {text: "a\n\nb", wantInput: "a  b", wantTextArea: "a\n\nb"},
		"only a newline":   {text: "\n", wantInput: "", wantTextArea: "\n"},
		"wide and emoji 👍": {text: "日本\n👍", wantInput: "日本 👍", wantTextArea: "日本\n👍"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			submits := 0
			submit := func(string) { submits++ }

			in := NewInput(WithInputAutoFocus(true), WithInputOnSubmit(submit))
			host := &pasteHost{pasteProbe: pasteProbe{consume: true}, child: in}
			newPasteTestApp(host).Dispatch(PasteEvent{Text: tt.text})
			if got := in.Text(); got != tt.wantInput {
				t.Errorf("Input text = %q, want %q", got, tt.wantInput)
			}

			ta := NewTextArea(WithTextAreaAutoFocus(true), WithTextAreaOnSubmit(submit))
			host = &pasteHost{pasteProbe: pasteProbe{consume: true}, child: ta}
			newPasteTestApp(host).Dispatch(PasteEvent{Text: tt.text})
			if got := ta.Text(); got != tt.wantTextArea {
				t.Errorf("TextArea text = %q, want %q", got, tt.wantTextArea)
			}

			if submits != 0 {
				t.Errorf("paste submitted %d times, want 0", submits)
			}
			if len(host.pastes) != 0 || len(host.keys) != 0 {
				t.Errorf("host saw pastes %q and keys %v; the focused widget should win", host.pastes, host.keys)
			}
		})
	}
}

func TestDispatchPaste_UnfocusedInputDoesNotReceive(t *testing.T) {
	in := NewInput()
	host := &pasteHost{pasteProbe: pasteProbe{consume: true}, child: in}
	newPasteTestApp(host).Dispatch(PasteEvent{Text: "x"})
	if in.Text() != "" {
		t.Errorf("unfocused input text = %q, want empty", in.Text())
	}
	if !reflect.DeepEqual(host.pastes, []string{"x"}) {
		t.Errorf("host pastes = %q, want [x]", host.pastes)
	}
}

func TestDispatchPaste_UnconsumedReplaysAsKeys(t *testing.T) {
	probe := &pasteProbe{}
	newPasteTestApp(probe).Dispatch(PasteEvent{Text: "a\n\tb"})
	want := []KeyEvent{
		{Key: KeyRune, Rune: 'a'},
		{Key: KeyEnter},
		{Key: KeyTab},
		{Key: KeyRune, Rune: 'b'},
	}
	if !reflect.DeepEqual(probe.keys, want) {
		t.Errorf("keys = %v, want %v", probe.keys, want)
	}
}

func TestDispatchPaste_TrappingScopeSkipsBackground(t *testing.T) {
	probe := &pasteProbe{consume: true}
	app := newPasteTestApp(probe)
	app.focus.ScopeTo(New())
	app.Dispatch(PasteEvent{Text: strings.Repeat("x", 3)})
	if len(probe.pastes) != 0 {
		t.Errorf("background component received pastes %q", probe.pastes)
	}
}
