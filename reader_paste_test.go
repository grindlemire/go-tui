//go:build !windows

package tui

import (
	"reflect"
	"testing"
)

func decodePasteChunks(chunks ...string) []Event {
	var (
		p      pasteDecoder
		events []Event
		rest   []byte
	)
	for _, c := range chunks {
		var evs []Event
		evs, rem := p.parse(append(rest, c...))
		rest = append([]byte(nil), rem...)
		events = append(events, evs...)
	}
	return events
}

func TestPasteDecoder(t *testing.T) {
	type tc struct {
		input string
		want  []Event
	}

	a, b := KeyEvent{Key: KeyRune, Rune: 'a'}, KeyEvent{Key: KeyRune, Rune: 'b'}
	tests := map[string]tc{
		"line endings become newlines": {
			input: "\x1b[200~1\r2\r\n3\n4\x1b[201~",
			want:  []Event{PasteEvent{Text: "1\n2\n3\n4"}},
		},
		"keys around a paste": {
			input: "a\x1b[200~x\x1b[201~b",
			want:  []Event{a, PasteEvent{Text: "x"}, b},
		},
		"two pastes": {
			input: "\x1b[200~x\x1b[201~\x1b[200~y\x1b[201~",
			want:  []Event{PasteEvent{Text: "x"}, PasteEvent{Text: "y"}},
		},
		"control characters and invalid UTF-8 are dropped": {
			input: "\x1b[200~\x1b[31mr\x07\xff\ted\x1b[201~",
			want:  []Event{PasteEvent{Text: "[31mr\ted"}},
		},
		"empty": {
			input: "\x1b[200~\x1b[201~",
			want:  []Event{PasteEvent{}},
		},
		"no paste": {
			input: "ab",
			want:  []Event{a, b},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := decodePasteChunks(tt.input); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("events = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestPasteDecoder_SplitAnywhere(t *testing.T) {
	input := "a\x1b[200~x\ré日\x1b[201~b"
	want := decodePasteChunks(input)
	for i := 1; i < len(input); i++ {
		if got := decodePasteChunks(input[:i], input[i:]); !reflect.DeepEqual(got, want) {
			t.Errorf("split at %d: events = %#v, want %#v", i, got, want)
		}
	}
}

func TestPasteDecoder_StartMarkerCutByRead(t *testing.T) {
	want := []Event{PasteEvent{Text: "x"}}
	if got := decodePasteChunks("\x1b[20", "0~x\x1b[201~"); !reflect.DeepEqual(got, want) {
		t.Errorf("events = %#v, want %#v", got, want)
	}
}

func TestBracketedPaste_FollowsReaderSupport(t *testing.T) {
	type tc struct {
		reader EventReader
		want   bool
	}

	tests := map[string]tc{
		"decoding reader": {reader: &stdinReader{}, want: true},
		"other reader":    {reader: NewMockEventReader(), want: false},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			term := NewMockTerminal(10, 5)
			app := &App{terminal: term, reader: tt.reader}
			app.enableInputReporting()
			if got := term.IsBracketedPasteEnabled(); got != tt.want {
				t.Errorf("enabled = %v, want %v", got, tt.want)
			}
			app.disableInputReporting()
			if term.IsBracketedPasteEnabled() {
				t.Error("still enabled after disableInputReporting")
			}
		})
	}
}
