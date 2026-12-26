package tui

import "unicode/utf8"

// GetRoot implements Viewable. Returns the element itself.
func (e *Element) GetRoot() *Element { return e }

// GetWatchers implements Viewable. Elements have no standalone watchers.
func (e *Element) GetWatchers() []Watcher { return nil }

// SetStyle updates the layout style and marks the element dirty.
func (e *Element) SetStyle(style LayoutStyle) {
	e.style = style
	e.MarkDirty()
}

// SetHeight updates the element's height after creation and marks it (and its
// ancestors) dirty so layout recomputes on the next frame. Intended for retained
// elements held across renders; a setter on an element recreated each render has
// no lasting effect. Pass tui.Fixed(n), tui.Percent(p), or tui.Auto().
func (e *Element) SetHeight(v Value) {
	e.style.Height = v
	e.MarkDirty()
}

// SetWidth updates the element's width after creation and marks it (and its
// ancestors) dirty so layout recomputes on the next frame. Intended for retained
// elements held across renders; a setter on an element recreated each render has
// no lasting effect. Pass tui.Fixed(n), tui.Percent(p), or tui.Auto().
func (e *Element) SetWidth(v Value) {
	e.style.Width = v
	e.MarkDirty()
}

// Style returns the current layout style.
func (e *Element) Style() LayoutStyle {
	return e.style
}

// Border returns the style for all borders.
func (e *Element) Border() Borders {
	return e.border
}

// SetBorder sets uniform border style on all sides.
func (e *Element) SetBorder(border BorderStyle) {
	e.border = BorderAll(border)
}

// SetBorderTRBL sets border style using CSS order: Top, Right, Bottom, Left.
func (e *Element) SetBorderTRBL(top, right, bottom, left BorderStyle) {
	e.border = Borders{Top: top, Right: right, Bottom: bottom, Left: left}
}

// BorderStyle returns the unfocused border style, the one SetBorderStyle
// sets and Blur restores. Rendering reads activeBorderStyle.
func (e *Element) BorderStyle() Style {
	return *e.borderStyleSlot()
}

// FocusBorderStyle returns the border style used when focused, or nil.
func (e *Element) FocusBorderStyle() *Style {
	return e.focusBorderStyle
}

// SetFocusBorderStyle sets the border style used when focused (nil = no change on focus).
func (e *Element) SetFocusBorderStyle(s *Style) {
	e.focusBorderStyle = s
}

// activeBorderStyle returns the border style to use for rendering.
// If the element is focused and a focus border style is set, that is used;
// otherwise the normal border style is the fallback.
func (e *Element) activeBorderStyle() Style {
	if e.focused && e.focusBorderStyle != nil {
		return *e.focusBorderStyle
	}
	return e.borderStyle
}

// SetBorderStyle sets the style used to render the border. While a focus
// highlight is showing, the new style takes effect on blur.
func (e *Element) SetBorderStyle(style Style) {
	*e.borderStyleSlot() = style
}

// BorderTitle returns the title string drawn in the top border, or "" if none.
func (e *Element) BorderTitle() string {
	return e.borderTitle
}

// SetBorderTitle sets the title string drawn in the top border.
func (e *Element) SetBorderTitle(title string) {
	e.borderTitle = title
}

// BorderTitleAlign returns the alignment of the border title.
func (e *Element) BorderTitleAlign() TextAlign {
	return e.borderTitleAlign
}

// SetBorderTitleAlign sets the alignment of the border title.
func (e *Element) SetBorderTitleAlign(align TextAlign) {
	e.borderTitleAlign = align
}

// BorderTitleStyle returns the title text style, or nil if using borderStyle.
func (e *Element) BorderTitleStyle() *Style {
	return e.borderTitleStyle
}

// SetBorderTitleStyle sets the title text style (nil = use borderStyle).
func (e *Element) SetBorderTitleStyle(s *Style) {
	e.borderTitleStyle = s
}

// titleStyle returns the style to use for the border title.
// If a specific title style was set via WithBorderTitleStyle, it is used;
// otherwise the element's active border style (focus-aware) is the fallback.
func (e *Element) titleStyle() Style {
	if e.borderTitleStyle != nil {
		return *e.borderTitleStyle
	}
	return e.activeBorderStyle()
}

// Background returns the background style, or nil if transparent.
func (e *Element) Background() *Style {
	return e.background
}

// SetBackground sets the background style. Pass nil for transparent.
func (e *Element) SetBackground(style *Style) {
	e.background = style
}

// --- Text API ---

// Text returns the text content.
func (e *Element) Text() string {
	return e.text
}

// SetText updates the text content.
// Width remains Auto so the flex algorithm uses IntrinsicSize(),
// which correctly accounts for text dimensions, padding, and border.
func (e *Element) SetText(content string) {
	e.text = content
	e.richText = nil
	e.MarkDirty()
}

// TextStyle returns the style used to render the text.
func (e *Element) TextStyle() Style {
	return e.textStyle
}

// SetTextStyle sets the style used to render the text.
// Setting this explicitly prevents inheritance from the parent element.
func (e *Element) SetTextStyle(style Style) {
	e.textStyle = style
	e.textStyleSet = true
}

// TextAlign returns the text alignment.
func (e *Element) TextAlign() TextAlign {
	return e.textAlign
}

// SetTextAlign sets the text alignment.
func (e *Element) SetTextAlign(align TextAlign) {
	e.textAlign = align
}

// --- Truncate API ---

// Truncate returns whether text truncation is enabled.
func (e *Element) Truncate() bool {
	return e.truncate
}

// SetTruncate sets whether text should be truncated with ellipsis on overflow.
func (e *Element) SetTruncate(truncate bool) {
	e.truncate = truncate
	e.MarkDirty()
}

// --- Wrap API ---

// wrapsText returns true if this element should wrap text content.
func (e *Element) wrapsText() bool {
	return !e.noWrap
}

// Wrap returns whether text content wraps within this element's width.
// Wrapping is enabled by default.
func (e *Element) Wrap() bool {
	return !e.noWrap
}

// SetWrap sets whether text content wraps within this element's width.
// Wrapping is enabled by default; disabling it keeps text on a single line.
func (e *Element) SetWrap(wrap bool) {
	e.noWrap = !wrap
	e.MarkDirty()
}

// --- Hidden API ---

// Hidden returns whether this element is hidden.
func (e *Element) Hidden() bool {
	return e.hidden
}

// SetHidden sets whether this element is excluded from layout and rendering.
func (e *Element) SetHidden(hidden bool) {
	e.hidden = hidden
	e.MarkDirty()
}

// --- Overlay API ---

// IsOverlay returns whether this element is rendered in the overlay pass.
func (e *Element) IsOverlay() bool {
	return e.overlay
}

// Apply applies option functions to an existing element.
func (e *Element) Apply(opts ...Option) {
	for _, opt := range opts {
		opt(e)
	}
}

// --- Overflow API ---

// Overflow returns the overflow mode.
func (e *Element) Overflow() OverflowMode {
	return e.overflow
}

// SetOverflow sets the overflow mode.
func (e *Element) SetOverflow(mode OverflowMode) {
	e.overflow = mode
	e.MarkDirty()
}

// Component returns the component instance that rendered this element,
// or nil if the element was not created by a mounted component.
func (e *Element) Component() Component {
	return e.component
}

// stringWidth returns the display width of a string in terminal cells, measured
// per grapheme cluster. A flag, ZWJ family emoji, skin-tone emoji, or decomposed
// accented letter counts as the single glyph the terminal paints rather than the
// sum of its code points.
//
// StringWidth is the exported wrapper.
//
// StringWidth is the correct width function for strings and for cursor-column
// math: it measures whole grapheme clusters, so a multi-rune glyph advances the
// column by the cell width the terminal actually paints. Use it (not RuneWidth)
// when computing a cursor position or the width of a span of text. RuneWidth is
// low-level: it reports a single rune's width and is wrong for multi-rune
// clusters (a combining mark or ZWJ joiner counts as 1 there).
func StringWidth(s string) int { return stringWidth(s) }

func stringWidth(s string) int {
	if isASCII(s) {
		return len(s)
	}
	width := 0
	for len(s) > 0 {
		_, cw, size := nextCluster(s)
		if size == 0 {
			break
		}
		width += cw
		s = s[size:]
	}
	return width
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
