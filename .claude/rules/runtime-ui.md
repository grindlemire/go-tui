---
paths:
  - "/*.go"
  - "internal/layout/**"
  - "internal/markdown/**"
  - "internal/highlight/**"
---

# Root `tui` Runtime & Layout Rules

## File Organization in Root `tui`

- **App & screen modes**: `app.go`, `app_options.go`, `app_loop.go`, `app_lifecycle.go`, `app_render.go`, `app_events.go`, `app_hover.go`, `app_overlay.go`, `app_screen.go`, `app_inline_startup.go`, `app_resize_*.go`, `app_suspend_*.go`.
- **Elements & styling**: `element.go`, `element_options*.go`, `element_accessors.go`, `element_tree.go`, `element_layout.go`, `element_render.go`, `element_focus.go`, `element_hover.go`, `element_scroll.go`, `element_watchers.go`, `class.go`, `style.go`, `color.go`, `border.go`, `richtext.go`.
- **Buffer & terminal I/O**: `buffer.go`, `cell.go`, `render*.go`, `escape.go`, `terminal*.go`, `caps.go`, `inline_*.go`, `cursor.go`, `print.go`, `stream_writer.go`.
- **Input, focus & reactivity**: `event.go`, `key.go`, `keymap.go`, `dispatch.go`, `parse.go`, `reader*.go`, `focus*.go`, `click.go`, `ref.go`, `component.go`, `mount*.go`, `state.go`, `dirty.go`, `watcher*.go`, `events.go`.
- **Built-in stateful widgets**: `input*.go`, `textarea*.go`, `modal*.go`, `markdown*.go`, `highlight.go`.

## Core Runtime Invariants

- **Traversal order**: Component event dispatch (key/mouse) and watcher collection use **BFS**; focus discovery (`WalkFocusables`) and rendering (`RenderTree`) use **DFS**.
- **Component mounting (`mount.go`)**: `App.Mount` / `MountInstance` caches stateful `Component` instances across renders and runs mark-and-sweep cleanup (`mounts.sweep()`) after each frame—calling `PropsUpdater.UpdateProps`, `AppBinder`/`AppUnbinder`, `Initializer` cleanup funcs, and starting/stopping mounted watchers.
- **Do not merge child `KeyMap()`s onto a host component**: When a hand-written component hosts multiple focusable widgets (e.g., `TextArea` + `Input`), mount each via `app.Mount`. `OnFocused` only gates on focus when the binding's owning component is mounted and implements `IsFocused()`; merging onto a host without `IsFocused()` drops the focus gate (the dispatch builder errors when it detects this).
- **Focus persistence & click-to-focus**: `FocusManager.refreshFromTree` (`focus.go`) re-identifies the focused element after re-renders via `focusTarget` (owning component + key path or focusable index) and blurs it if removed. Left-click (`focusAt` in `app_events.go`) focuses the nearest tab stop at or above the hit element within the active scope.
- **Preemptive key dispatch**: `OnPreemptStop` bindings run in a preemptive pass before normal tree-order dispatch (`dispatch.go`). `Modal` uses `OnPreemptStop(AnyKey, ...)` when `trapFocus` is enabled to block parent key handlers.
- **Scroll, hit testing & hover**:
  - `scrollViewport` (`element_scroll.go`) is shared by rendering and `ElementAt` hit testing (`element_watchers.go`). Mouse events bubble from the hit element up to the hit scope (topmost modal or root) so wheel events reach scrollable ancestors.
  - `carryScrollOffsets` preserves scroll positions across re-renders unless overridden by `WithScrollOffset`.
  - `app_hover.go` tracks hovered elements by tree path (key or sibling index, since `Element` trees rebuild on every render), coalesces `MouseMove` events, and auto-enables terminal motion reporting on first rendered hover element (inline mode still requires `tui.WithMouse()`).
- **Modals & inline mode**:
  - Overlay elements (`WithOverlay`) are excluded from normal flexbox layout and normal tree draw, rendering instead in `App.renderOverlays` (`app_render.go`) with `FocusManager.ScopeTo` and backdrop (`ApplyDim` / `FillBlank`).
  - **Modals are not supported in inline mode**: `registerOverlay` (`app_overlay.go`) skips registration and logs via `debug.Log` when `inlineHeight > 0` and not in alternate screen mode (`EnterAlternateScreen()` required first).
- **Atomic terminal flush**: `App.Render` wraps terminal output in synchronized-update sequences (`beginSyncUpdate` / `defer endSyncUpdate`) and calls `placeCursor()` last after `postRenderHook`.
- **Markdown & code highlighting**: `Markdown` (`markdown.go`) owns no scroll or key bindings (wrap in a scrollable container) and caches the last parsed `[]Block` from `internal/markdown`. Fenced code blocks highlight Go, JSON, Bash, and JS/TS via `MarkdownTheme.CodeHighlighter` (`highlight.go` + `internal/highlight`). Both `internal/markdown` and `internal/highlight` must remain zero-dependency leaf packages with no `tui` import.
