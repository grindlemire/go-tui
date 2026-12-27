package tui

// Dispatch routes a single event through go-tui's dispatch system.
// KeyEvent goes through the dispatch table (component model) or global key handler
// (legacy), then falls through to the focus manager.
// MouseEvent is translated for inline mode, dispatched to MouseListener components,
// then hit-tested against elements.
// PasteEvent goes to PasteListener components, or is replayed as key events.
// ResizeEvent updates buffer dimensions.
// UpdateEvent executes the queued closure.
// Returns true if the event was consumed.
func (a *App) Dispatch(event Event) bool {
	a.hoverStale = true
	switch e := event.(type) {
	case UpdateEvent:
		if e.fn != nil {
			e.fn()
		}
		return true

	case KeyEvent:
		e.app = a
		// Component model path: use broadcast dispatch table.
		if a.dispatchTable != nil {
			if a.dispatchTable.dispatch(e) {
				return true
			}
			// Ctrl+Z fallback if not consumed
			if e.Key == KeyRune && e.Rune == 'z' && e.Mod == ModCtrl {
				a.suspend()
				return true
			}
		} else {
			// Legacy path: global key handler
			if a.globalKeyHandler != nil && a.globalKeyHandler(e) {
				return true
			}
			if e.Key == KeyRune && e.Rune == 'z' && e.Mod == ModCtrl {
				a.suspend()
				return true
			}
		}
		return a.focus.Dispatch(e)

	case MouseEvent:
		e.app = a
		// Inline mode: translate terminal-space Y to buffer-space Y
		if !a.inAlternateScreen && a.inlineHeight > 0 {
			e.Y -= a.inlineStartRow
			if e.Y < 0 || e.Y >= a.inlineHeight {
				a.dispatchMouseHover(e.X, e.Y, false)
				return false
			}
		}
		a.dispatchMouseHover(e.X, e.Y, true)
		if e.Button == MouseLeft && e.Action == MousePress {
			a.focusAt(e.X, e.Y)
		}
		// Component model: dispatch to MouseListener components first
		if a.dispatchMouseToComponents(e) {
			return true
		}
		// Element hit testing: the event bubbles from the element under the
		// pointer up to the hit scope, so a wheel over a row scrolls the
		// nearest scrollable ancestor.
		scope := a.hitScope()
		if scope == nil {
			return false
		}
		for el := scope.ElementAt(e.X, e.Y); el != nil; el = el.parent {
			if el.HandleEvent(e) {
				return true
			}
			if el == scope {
				break
			}
		}
		return false

	case PasteEvent:
		e.app = a
		return a.dispatchPaste(e)

	case ResizeEvent:
		if a.inAlternateScreen {
			a.buffer.Resize(e.Width, e.Height)
		} else if a.inlineHeight > 0 {
			a.syncInlineGeometryOnResize(e.Width, e.Height)
		} else {
			a.buffer.Resize(e.Width, e.Height)
		}
		if a.root != nil {
			a.root.MarkDirty()
		}
		a.needsFullRedraw = true
		return true
	}

	// Unknown event types fall through to the focus manager.
	return a.focus.Dispatch(event)
}

// focusAt focuses the nearest tab stop at or above the element under (x, y),
// like a browser click. A click with no tab stop there leaves focus alone.
func (a *App) focusAt(x, y int) {
	scope := a.hitScope()
	if scope == nil {
		return
	}
	for el := scope.ElementAt(x, y); el != nil; el = el.parent {
		if el.IsFocusable() && el.IsTabStop() {
			// A modal that traps focus keeps clicks out, as it does Tab.
			if a.focus.isInScope(el) {
				a.focus.SetFocus(el)
			}
			return
		}
		if el == scope {
			return
		}
	}
}

// dispatchPaste offers a paste to the focused PasteListener, then to listeners
// that have no focus state. Unconsumed text is replayed as key events, so
// components that only bind keys still receive it.
func (a *App) dispatchPaste(e PasteEvent) bool {
	var focused, unfocusable []PasteListener
	walkComponents(a.rootComponent, a.root, func(comp Component) {
		pl, ok := comp.(PasteListener)
		if !ok {
			return
		}
		if fq, ok := comp.(focusQuerier); !ok {
			unfocusable = append(unfocusable, pl)
		} else if fq.IsFocused() {
			focused = append(focused, pl)
		}
	})
	// A modal that traps focus keeps pastes from the components behind it.
	if a.focus.scope != nil {
		unfocusable = nil
	}
	for _, pl := range append(focused, unfocusable...) {
		if pl.HandlePaste(e) {
			return true
		}
	}
	if a.focus.Dispatch(e) {
		return true
	}

	consumed := false
	for _, r := range e.Text {
		ke := KeyEvent{Key: KeyRune, Rune: r}
		switch r {
		case '\n':
			ke = KeyEvent{Key: KeyEnter}
		case '\t':
			ke = KeyEvent{Key: KeyTab}
		}
		if a.Dispatch(ke) {
			consumed = true
		}
	}
	return consumed
}

// dispatchMouseToComponents walks the component tree and dispatches a mouse
// event to all MouseListener components. Returns true if any consumed it.
func (a *App) dispatchMouseToComponents(me MouseEvent) bool {
	if a.root == nil {
		return false
	}
	consumed := false
	walkComponents(a.rootComponent, a.root, func(comp Component) {
		if consumed {
			return
		}
		if ml, ok := comp.(MouseListener); ok {
			if ml.HandleMouse(me) {
				consumed = true
			}
		}
	})
	return consumed
}

// readInputEvents reads terminal input in a goroutine and queues events.
func (a *App) readInputEvents() {
	for {
		select {
		case <-a.stopCh:
			return
		default:
		}

		event, ok := a.reader.PollEvent(a.inputLatency)
		if !ok {
			continue
		}

		select {
		case a.inputEvents <- event:
		case <-a.stopCh:
			return
		}
	}
}

// estimateInlineGeometry assumes the terminal left its rows alone: the widget
// moves with the bottom of the screen. Used when the terminal can't report where
// the widget went.
func (a *App) estimateInlineGeometry(width, termHeight int) {
	oldStart := a.inlineStartRow
	a.inlineStartRow = max(termHeight-a.inlineHeight, 0)
	if a.inlineLayout.rowsBelow > 0 {
		// A shrink left the widget above the bottom: keep it under the history.
		a.inlineStartRow = min(oldStart, a.inlineStartRow)
		a.inlineLayout.rowsBelow = max(termHeight-a.inlineStartRow-a.inlineHeight, 0)
	}
	// Terminal grew: the old widget band sits above the new start row and must
	// be cleared on the next full redraw. Min across rapid resize events: the
	// band may sit anywhere down to the lowest start row since the last paint.
	if oldStart < a.inlineStartRow && (!a.inlineClearPending || oldStart < a.inlineClearFromRow) {
		a.inlineClearFromRow = oldStart
		a.inlineClearPending = true
	}
	if a.buffer.Width() == width {
		return
	}

	a.buffer.Resize(width, a.inlineHeight)
	a.invalidateInlineLayoutForWidthChange(a.inlineStartRow)
}
