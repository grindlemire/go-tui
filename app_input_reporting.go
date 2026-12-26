package tui

// mouseMotionTerminal is implemented by terminals that can report pointer
// motion with no button held. Optional so custom Terminal implementations
// keep compiling.
type mouseMotionTerminal interface {
	EnableMouseMotion()
	DisableMouseMotion()
}

// mouseMotionReader is implemented by readers that filter motion themselves
// (the Windows console reports every move regardless of terminal modes).
type mouseMotionReader interface {
	setMouseMotion(enabled bool)
}

// bracketedPasteTerminal is implemented by terminals that can mark pastes.
type bracketedPasteTerminal interface {
	EnableBracketedPaste()
	DisableBracketedPaste()
}

// bracketedPasteReader is implemented by readers that decode paste markers.
// Without one the markers would surface as stray input, so the mode stays off.
type bracketedPasteReader interface {
	decodesBracketedPaste()
}

func (a *App) setBracketedPaste(enabled bool) {
	pt, ok := a.terminal.(bracketedPasteTerminal)
	if !ok {
		return
	}
	if _, ok := a.reader.(bracketedPasteReader); !ok {
		return
	}
	if enabled {
		pt.EnableBracketedPaste()
	} else {
		pt.DisableBracketedPaste()
	}
}

// enableInputReporting turns on the input-reporting mode appropriate for the
// run. With mouse enabled we report mouse events (clicks, wheel). With mouse
// disabled in full-screen mode we instead enable alternate-scroll, so the mouse
// wheel still scrolls (the terminal translates wheel notches into cursor keys)
// while native text selection and OSC 8 link clicking keep working. Inline mode
// with mouse off enables neither: there is no alternate screen for the terminal
// to gate alternate-scroll on, and we leave the wheel to the host terminal so
// scrollback stays usable. Dynamic alternate-screen overlays are left alone too;
// alternate-scroll tracks the base full-screen mode only.
//
// Bracketed paste is on in every mode.
func (a *App) enableInputReporting() {
	a.setBracketedPaste(true)
	if a.mouseEnabled {
		a.terminal.EnableMouse()
		if a.mouseMotion {
			a.setMouseMotion(true)
		}
		return
	}
	if a.baseFullScreenNoMouse() {
		a.terminal.EnableAltScroll()
	}
}

// disableInputReporting undoes enableInputReporting, matching the same mode
// selection so we only disable what we turned on.
func (a *App) disableInputReporting() {
	a.setBracketedPaste(false)
	if a.mouseEnabled {
		if a.mouseMotion {
			a.setMouseMotion(false)
		}
		a.terminal.DisableMouse()
		return
	}
	if a.baseFullScreenNoMouse() {
		a.terminal.DisableAltScroll()
	}
}

// setMouseMotion toggles motion reporting on whichever of the terminal and
// reader support it.
func (a *App) setMouseMotion(enabled bool) {
	if mt, ok := a.terminal.(mouseMotionTerminal); ok {
		if enabled {
			mt.EnableMouseMotion()
		} else {
			mt.DisableMouseMotion()
		}
	}
	if mr, ok := a.reader.(mouseMotionReader); ok {
		mr.setMouseMotion(enabled)
	}
}

// baseFullScreenNoMouse reports whether the app is in its base full-screen mode
// (not inline, not a dynamic alternate-screen overlay) with mouse reporting off,
// which is exactly when alternate-scroll should be active.
func (a *App) baseFullScreenNoMouse() bool {
	return !a.mouseEnabled && a.inlineHeight == 0 && !a.inAlternateScreen
}
