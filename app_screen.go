package tui

// EnterAlternateScreen switches to alternate screen mode for full-screen UI.
// The current scrollback position is preserved and will be restored on exit.
// Use this for overlays like settings panels that should not affect terminal history.
// If already in alternate mode, this is a no-op.
func (a *App) EnterAlternateScreen() error {
	// Guard: already in alternate mode
	if a.inAlternateScreen {
		return nil
	}

	a.syncInlineSize()

	// Save current inline mode state for restoration
	a.savedInlineHeight = a.inlineHeight
	a.savedInlineStartRow = a.inlineStartRow
	a.savedInlineLayout = a.inlineLayout

	// Get terminal dimensions
	width, height := a.terminal.Size()

	// If currently in inline mode, clear the inline region first
	if a.inlineHeight > 0 {
		a.terminal.SetCursor(0, a.inlineStartRow)
		a.terminal.ClearToEnd()
		// The terminal restores the cursor here on exit.
		a.inlineCursorX, a.inlineCursorY = 0, 0
		a.inlineCursorKnown = !a.manualCursor
	}

	// Enter alternate screen via terminal
	a.terminal.EnterAltScreen()

	// Update internal state to full-screen mode
	a.inAlternateScreen = true
	a.inlineHeight = 0
	a.inlineStartRow = 0

	// Resize buffer to full terminal size
	a.buffer.Resize(width, height)

	// Mark for full redraw
	if a.root != nil {
		a.root.MarkDirty()
	}
	a.needsFullRedraw = true
	a.MarkDirty()

	return nil
}

// ExitAlternateScreen returns to normal mode, restoring the previous scrollback.
// If not in alternate mode, this is a no-op.
func (a *App) ExitAlternateScreen() error {
	// Guard: not in alternate mode
	if !a.inAlternateScreen {
		return nil
	}

	// Exit alternate screen - this restores the original terminal content
	a.terminal.ExitAltScreen()

	// Restore inline mode state
	a.inlineHeight = a.savedInlineHeight
	a.inlineStartRow = a.savedInlineStartRow
	a.inlineLayout = a.savedInlineLayout
	a.inAlternateScreen = false

	// Get terminal dimensions
	width, height := a.terminal.Size()

	// Reconfigure buffer for restored mode
	if a.inlineHeight > 0 {
		// Inline mode: keep the start row unless the terminal got too short
		// for it, resize buffer to inline height
		a.inlineStartRow = max(min(a.savedInlineStartRow, height-a.inlineHeight), 0)
		a.inlineLayout.rowsBelow = max(height-a.inlineStartRow-a.inlineHeight, 0)
		a.inlineLayout.clamp(a.inlineStartRow)
		a.buffer.Resize(width, a.inlineHeight)
		a.syncInlineSize()
	} else {
		// Was full-screen normal mode (started with alternate screen)
		// Re-enter alternate screen since that's the normal state for full-screen apps
		a.terminal.EnterAltScreen()
		a.buffer.Resize(width, height)
	}

	// Mark for full redraw
	if a.root != nil {
		a.root.MarkDirty()
	}
	a.needsFullRedraw = true
	a.MarkDirty()

	return nil
}

// IsInAlternateScreen returns true if currently in alternate screen mode.
func (a *App) IsInAlternateScreen() bool {
	return a.inAlternateScreen
}
