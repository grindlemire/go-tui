package tui

import "github.com/grindlemire/go-tui/internal/debug"

// Render performs layout and renders to the terminal if the dirty flag is set.
// No-op if nothing has changed since the last render. After rendering, the
// dispatch table is rebuilt from the current component tree.
// Use RenderFull() to force a re-render regardless of dirty state.
func (a *App) Render() {
	if !a.checkAndClearDirty() {
		return
	}
	a.renderFrame()
	a.rebuildDispatchTable()
	a.enableHoverMotion()
	a.recheckHover()
}

// renderFrame performs the actual render cycle: clear buffer, re-render
// components, render element tree, flush to terminal.
func (a *App) renderFrame() {
	a.syncInlineSize()
	width, termHeight := a.terminal.Size()

	// Determine the render height based on mode
	renderHeight := termHeight
	if !a.inAlternateScreen && a.inlineHeight > 0 {
		renderHeight = a.inlineHeight
	}

	// Ensure buffer matches expected size (handles rapid resize). No terminal
	// clear here: needsFullRedraw routes through RenderFull, which clears
	// inside the synchronized update window instead of flashing before it.
	if a.buffer.Width() != width || a.buffer.Height() != renderHeight {
		if a.inAlternateScreen {
			// Alternate screen mode: always use full-screen sizing
			a.buffer.Resize(width, termHeight)
		} else if a.inlineHeight > 0 {
			// Inline mode: keep buffer height fixed to inlineHeight.
			a.syncInlineGeometryOnResize(width, termHeight)
			width = a.buffer.Width()
		} else {
			// Full screen mode: resize buffer
			a.buffer.Resize(width, termHeight)
		}
		if a.root != nil {
			a.root.MarkDirty()
		}
		a.needsFullRedraw = true
	}

	// Clear buffer
	a.buffer.Clear()

	// Clear overlay registrations from previous frame
	a.clearOverlays()

	// Pre-render hook runs before component re-render (buffer is clear, state is fresh)
	if a.preRenderHook != nil {
		a.preRenderHook()
	}

	// If a root component is set, re-render it to get a fresh element tree.
	// This is the core of the reactivity cycle: state changes → dirty → re-render
	// component → new element tree with updated state reads.
	a.rerenderComponent()

	// Re-read renderHeight in case SetInlineHeight was called during component render
	if !a.inAlternateScreen && a.inlineHeight > 0 {
		renderHeight = a.inlineHeight
		width = a.buffer.Width()
	}

	// Reset the focused element's cursor capture before rendering, so an element
	// that no longer draws this frame (hidden, or scrolled fully out of view)
	// reports no cursor instead of a stale position.
	a.resetFocusedCursor()

	// If root exists, render the element tree
	if a.root != nil {
		a.root.RenderTo(a.buffer, width, renderHeight)
	}

	a.renderOverlays(width, renderHeight)

	// Sweep mount cache: clean up components no longer in the tree.
	// Mount() marks active keys during Render(); sweep removes the rest.
	if a.mounts != nil {
		a.mounts.sweep()
		a.startPendingWatchers()
	}

	// Collect and start component watchers (once after first render)
	if !a.componentWatchersStarted {
		if a.root != nil {
			a.componentWatchers = collectComponentWatchers(a.rootComponent)
			for _, w := range a.componentWatchers {
				w.Start(a.watcherQueue, a.rootWatcherCh)
			}
		}
		a.componentWatchersStarted = true
	}

	// Flush to terminal (inline mode offsets Y coordinates). The output phase
	// is wrapped in a synchronized update so supporting terminals paint the
	// frame atomically; deferred so a panicking hook cannot leave the terminal
	// buffering forever.
	a.beginSyncUpdate()
	defer a.endSyncUpdate()
	if !a.inAlternateScreen && a.inlineHeight > 0 {
		a.renderInline()
	} else if a.needsFullRedraw {
		RenderFull(a.terminal, a.buffer)
		a.needsFullRedraw = false
	} else {
		Render(a.terminal, a.buffer)
	}
	if a.postRenderHook != nil {
		a.postRenderHook()
	}
	// Place the real terminal cursor last so it survives all cell writes and the
	// postRenderHook. This is the final terminal op of the frame.
	a.placeCursor()
}

// resetFocusedCursor clears the focused element's cursor capture before a render
// so an element that stops drawing this frame reports no cursor rather than a
// stale one. The render re-captures it if it draws.
func (a *App) resetFocusedCursor() {
	if f, ok := a.focus.Focused().(*Element); ok {
		f.clearCursorReport()
	}
}

// placeCursor drives the real terminal cursor from the focused element's
// CursorReporter at the end of a frame. It is the final terminal operation, run
// after Flush and postRenderHook so cell writes cannot clobber the placement.
// In inline mode the reported coordinates are offset by the inline start row,
// mirroring the renderer. No-op when WithManualCursor disabled management.
func (a *App) placeCursor() {
	if a.manualCursor {
		return
	}
	inline := !a.inAlternateScreen && a.inlineHeight > 0
	x, y, vis := 0, 0, false
	if reporter, ok := a.focus.Focused().(CursorReporter); ok {
		x, y, vis = reporter.ReportCursor()
	}
	if !vis {
		a.terminal.HideCursor()
		if _, ok := a.terminal.(cursorQuerier); ok && inline {
			a.parkInlineCursor(0, 0)
		}
		return
	}
	if inline {
		a.parkInlineCursor(x, y)
	} else {
		a.terminal.SetCursor(x, y)
	}
	a.terminal.ShowCursor()
}

// renderInline handles rendering for inline mode by offsetting Y coordinates.
func (a *App) renderInline() {
	var changes []CellChange

	if a.needsFullRedraw {
		// Build all cells as changes
		width := a.buffer.Width()
		height := a.buffer.Height()
		changes = make([]CellChange, 0, width*height)
		for y := range height {
			// The rows are cleared below. Trailing blanks are left unwritten,
			// since a terminal would wrap them onto a new row when narrowed.
			for x := range a.buffer.contentWidth(a.buffer.back, y) {
				cell := a.buffer.Cell(x, y)
				changes = append(changes, CellChange{X: x, Y: y + a.inlineStartRow, Cell: cell})
			}
		}
		// Clear only the inline region, not the whole screen. If a resize moved
		// the widget down, start clearing at the old start row so the stale
		// band above the new position is erased too.
		clearFrom := a.inlineStartRow
		if a.inlineClearPending {
			if a.inlineClearFromRow < clearFrom {
				clearFrom = a.inlineClearFromRow
			}
			a.inlineClearPending = false
		}
		// Defensive: never clear from a negative row, whatever produced it.
		clearFrom = max(clearFrom, 0)
		debug.Log("renderInline: fullRedraw — SetCursor(0, %d), ClearToEnd, flushing %dx%d cells at Y offset %d",
			clearFrom, width, height, a.inlineStartRow)
		a.terminal.SetCursor(0, clearFrom)
		a.terminal.ClearToEnd()
		a.needsFullRedraw = false
	} else {
		// Get diff and offset Y coordinates
		diff := a.buffer.Diff()
		changes = make([]CellChange, len(diff))
		for i, ch := range diff {
			changes[i] = CellChange{
				X:          ch.X,
				Y:          ch.Y + a.inlineStartRow,
				Cell:       ch.Cell,
				EraseToEOL: ch.EraseToEOL,
			}
		}
	}

	if len(changes) > 0 {
		a.terminal.Flush(changes)
	}
	a.buffer.Swap()
}

// RenderFull forces a complete redraw of the buffer to the terminal.
// This performs a full render cycle: re-renders the component tree (triggering
// state reads, overlay registration, and focus refresh), then flushes every
// cell to the terminal. Use this after resize events or when the terminal may
// be corrupted.
func (a *App) RenderFull() {
	width, height := a.terminal.Size()

	// Clear buffer
	a.buffer.Clear()

	// Clear overlay registrations from previous frame
	a.clearOverlays()

	// Pre-render hook runs before component re-render (buffer is clear, state is fresh)
	if a.preRenderHook != nil {
		a.preRenderHook()
	}

	// Re-render the component tree so overlays and state are up to date.
	a.rerenderComponent()

	// Reset the focused element's cursor capture (mirrors renderFrame).
	a.resetFocusedCursor()

	// If root exists, render the element tree
	if a.root != nil {
		a.root.RenderTo(a.buffer, width, height)
	}

	a.renderOverlays(width, height)
	if a.mounts != nil {
		a.startPendingWatchers()
	}

	// Full render to terminal, wrapped like renderFrame's output phase.
	a.beginSyncUpdate()
	defer a.endSyncUpdate()
	RenderFull(a.terminal, a.buffer)

	a.rebuildDispatchTable()
	if a.postRenderHook != nil {
		a.postRenderHook()
	}
	a.placeCursor()
	a.enableHoverMotion()
	a.recheckHover()
}

// syncUpdater is an optional capability in the http.Flusher style: only
// terminals that can promise atomic frame presentation implement it
// (ANSITerminal); mocks and emulators render unwrapped instead of stubbing it.
type syncUpdater interface {
	BeginSyncUpdate()
	EndSyncUpdate()
}

// Compile-time pin: renaming the ANSITerminal methods would otherwise
// silently disable frame synchronization (tests use their own implementers).
var _ syncUpdater = (*ANSITerminal)(nil)

func (a *App) beginSyncUpdate() {
	if s, ok := a.terminal.(syncUpdater); ok {
		s.BeginSyncUpdate()
	}
}

func (a *App) endSyncUpdate() {
	if s, ok := a.terminal.(syncUpdater); ok {
		s.EndSyncUpdate()
	}
}

// rerenderComponent re-renders the root component to produce a fresh element tree.
// Called by both Render() and RenderFull() to keep overlays and state in sync.
func (a *App) rerenderComponent() {
	if a.rootComponent == nil {
		return
	}
	el := a.rootComponent.Render(a)
	el.setAppRecursive(a)
	carryScrollOffsets(a.root, el)
	a.root = el
	// Fresh elements: re-apply hover: classes before layout.
	a.syncHoverStyles(false)
	// Refresh focusManager references: re-renders produce new Element
	// objects, so the focusManager's old references become stale.
	// Rebuild the focusable list from the current tree; refreshFromTree
	// finds the focused element again.
	a.focus.refreshFromTree(el)
}

// renderOverlays applies focus scoping and renders overlay elements (modals)
// on top of the main element tree. Called by both Render() and RenderFull().
func (a *App) renderOverlays(width, height int) {
	// Apply focus scoping so overlay elements get correct focus borders.
	focusScoped := false
	carriedInit := a.overlayFocusInit
	a.overlayFocusInit = false
	for i := len(a.overlays) - 1; i >= 0; i-- {
		if a.overlays[i].trapFocus {
			a.focus.ScopeTo(a.overlays[i].element)
			focusScoped = true
			// Move focus into the modal only on the first frame after open.
			// This avoids calling Next()/MarkDirty() on every render frame.
			if a.overlays[i].needsFocusInit || carriedInit {
				a.overlays[i].needsFocusInit = false
				current := a.focus.Focused()
				if current == nil || !a.focus.isInScope(current) {
					a.focus.Next()
				}
			}
			break
		}
	}
	if !focusScoped && a.focus.scope != nil {
		a.focus.ClearScope()
	}

	// Render overlay elements (modals) on top of the main tree
	for _, ov := range a.overlays {
		switch ov.backdrop {
		case "dim":
			a.buffer.ApplyDim()
		case "blank":
			a.buffer.FillBlank()
		}
		// Ensure overlay content children have an opaque background so the
		// backdrop effect doesn't bleed through the dialog body. The overlay
		// element itself stays transparent for backdrop click detection.
		for _, child := range ov.element.children {
			if child.background == nil {
				bg := NewStyle()
				child.background = &bg
			}
		}
		ov.element.RenderTo(a.buffer, width, height)
	}
}
