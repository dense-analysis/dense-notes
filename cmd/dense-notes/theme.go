package main

import (
	"image/color"
	"math"
	"runtime"

	"dense.notes/packages/icons"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Choose the palette once before building widgets. The editor and notebook
// also draw directly on the canvas, so they must agree with the theme.
type palette struct {
	paper, ink, sidebar, button, accent, link             color.NRGBA
	neutral, subtle, border, divider, selection, onAccent color.NRGBA
	variant                                               fyne.ThemeVariant
	reduceMotion                                          bool
}

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{uint8(hex >> 16), uint8(hex >> 8), uint8(hex), 255}
}

var colors = defaultPalette(theme.VariantLight)

func defaultPalette(variant fyne.ThemeVariant) palette {
	p := palette{
		paper: rgb(0xffffff), ink: rgb(0x19191c), sidebar: rgb(0xeeeff1),
		button: rgb(0xeff0f1), accent: rgb(0x086dd6), variant: variant,
	}
	if variant == theme.VariantDark {
		p.paper, p.ink = rgb(0x1b1e20), rgb(0xeff0f1)
		p.sidebar, p.button, p.accent = rgb(0x2a2e32), rgb(0x31363b), rgb(0x55aaff)
	}
	p.finish()
	return p
}

func blend(from, to color.NRGBA, percent int) color.NRGBA {
	mix := func(a, b uint8) uint8 { return uint8((int(a)*(100-percent) + int(b)*percent) / 100) }
	return color.NRGBA{mix(from.R, to.R), mix(from.G, to.G), mix(from.B, to.B), 255}
}

func luminance(c color.NRGBA) float64 {
	linear := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.04045 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return .2126*linear(c.R) + .7152*linear(c.G) + .0722*linear(c.B)
}

func contrast(a, b color.NRGBA) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + .05) / (min(x, y) + .05)
}

func (p *palette) finish() {
	// A desktop accent meant for a filled button may be too faint for
	// link text, focus rings or the insertion caret on the page.
	for i := 0; i < 10 && contrast(p.paper, p.accent) < 3; i++ {
		p.accent = blend(p.accent, p.ink, 20)
	}
	p.link = p.accent
	for i := 0; i < 10 && contrast(p.paper, p.link) < 4.5; i++ {
		p.link = blend(p.link, p.ink, 20)
	}
	p.neutral = blend(p.paper, p.ink, 68)
	p.subtle = blend(p.paper, p.ink, 5)
	p.border = blend(p.paper, p.ink, 32)
	p.divider = blend(p.paper, p.ink, 15)
	p.selection = blend(p.paper, p.accent, 28)
	p.onAccent = rgb(0xffffff)
	if luminance(p.accent) > .179 {
		p.onAccent = rgb(0x000000)
	}
}

type notesTheme struct {
	fyne.Theme
	entrySize float32
}

func (t notesTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameForeground:
		return colors.ink
	case theme.ColorNamePlaceHolder, theme.ColorNameDisabled:
		return colors.neutral
	case theme.ColorNamePrimary:
		return colors.accent
	case theme.ColorNameHyperlink:
		return colors.link
	case theme.ColorNameForegroundOnPrimary:
		return colors.onAccent
	case theme.ColorNameInputBorder:
		return colors.border
	case theme.ColorNameShadow:
		return color.NRGBA{0, 0, 0, 0x1d}
	case theme.ColorNameSeparator:
		return colors.divider
	case theme.ColorNameButton:
		return colors.button
	case theme.ColorNameDisabledButton, theme.ColorNameHeaderBackground:
		return colors.subtle
	case theme.ColorNameSelection:
		return colors.selection
	case theme.ColorNameBackground:
		return colors.paper
	case theme.ColorNameInputBackground:
		if runtime.GOOS == "darwin" {
			return colors.subtle
		}
		return colors.paper
	case theme.ColorNameOverlayBackground:
		if runtime.GOOS == "darwin" {
			return colors.paper
		}
		return colors.sidebar
	case theme.ColorNameFocus, theme.ColorNameHover, theme.ColorNamePressed:
		tint := colors.accent
		tint.A = 45
		if name != theme.ColorNameHover {
			tint.A = 90
		}
		return tint
	}
	return t.Theme.Color(name, colors.variant)
}

func (t notesTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNameInputBorder:
		// Fyne also uses this width for the text insertion caret.
		if runtime.GOOS == "darwin" {
			return 2
		}
		return 1
	case theme.SizeNameSplitThickness:
		return 4
	case theme.SizeNameInlineIcon:
		return 20
	case theme.SizeNameInnerPadding:
		return 5
	case theme.SizeNamePadding:
		return 3
	case theme.SizeNameCaptionText:
		return 12
	case theme.SizeNameHeadingText:
		return 24
	case theme.SizeNameSubHeadingText:
		return 18
	case theme.SizeNameText:
		if t.entrySize > 0 {
			return t.entrySize
		}
		return 14
	case theme.SizeNameInputRadius, theme.SizeNameButtonRadius:
		if runtime.GOOS == "darwin" {
			return 6
		}
		return 4
	}
	return t.Theme.Size(name)
}

type editorTheme struct{ notesTheme }

func (t editorTheme) Size(name fyne.ThemeSizeName) float32 {
	if name == theme.SizeNameInputBorder {
		return 2 // Keep the caret visible in borderless fields.
	}
	return t.notesTheme.Size(name)
}

func (t editorTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameInputBackground, theme.ColorNameInputBorder:
		return color.Transparent
	}
	return t.notesTheme.Color(name, variant)
}

func cleanEntry(entry fyne.CanvasObject, size float32) fyne.CanvasObject {
	return container.NewThemeOverride(entry, editorTheme{notesTheme{Theme: theme.DefaultTheme(), entrySize: size}})
}

func inset(top, bottom, left, right float32, obj fyne.CanvasObject) *fyne.Container {
	return container.New(layout.NewCustomPaddedLayout(top, bottom, left, right), obj)
}

// Give adjacent actions more space than the compact text and list layouts.
const (
	buttonGap    float32 = 8
	buttonMargin float32 = 12
)

func buttonRow(objects ...fyne.CanvasObject) *fyne.Container {
	return container.New(layout.NewCustomPaddedHBoxLayout(buttonGap), objects...)
}

// Border layouts already separate a trailing action by one theme padding.
func trailingAction(action fyne.CanvasObject) fyne.CanvasObject {
	return inset(0, 0, buttonGap-theme.Padding(), 0, action)
}

func minimum(width, height float32, child fyne.CanvasObject) *fyne.Container {
	spacer := canvas.NewRectangle(color.Transparent)
	spacer.SetMinSize(fyne.NewSize(width, height))
	return container.NewStack(spacer, child)
}

func heading(s string, size float32, c color.Color) *canvas.Text {
	t := canvas.NewText(s, c)
	t.TextSize = size
	t.TextStyle.Bold = true
	return t
}

func caption(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.SizeName = theme.SizeNameCaptionText
	l.Importance = widget.LowImportance
	l.Truncation = fyne.TextTruncateEllipsis
	return l
}

func icon(name string) fyne.Resource {
	return theme.NewThemedResource(icons.Resource(name))
}

func button(label, symbol string, action func()) *widget.Button {
	b := widget.NewButtonWithIcon(label, icon(symbol), action)
	b.Importance = widget.LowImportance
	return b
}

// Give buttons without their own visible text a screen reader label.
type namedButton struct {
	widget.Button
	name string
}

func (b *namedButton) AccessibilityLabel() string { return b.name }

func newNamedButton(name string, icon fyne.Resource, action func()) *namedButton {
	b := &namedButton{name: name}
	b.Icon, b.OnTapped, b.Importance = icon, action, widget.LowImportance
	b.ExtendBaseWidget(b)
	return b
}

func menuItem(label, symbol string, action func()) *fyne.MenuItem {
	item := fyne.NewMenuItem(label, action)
	item.Icon = icon(symbol)
	return item
}

// Keep the Fyne button itself for focus, shortcuts and disabled states.
// Dialog actions get regular text, wider side padding and a thin outline.
type actionTheme struct{ fyne.Theme }

func (t actionTheme) Font(style fyne.TextStyle) fyne.Resource {
	style.Bold = false
	return t.Theme.Font(style)
}

func (t actionTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNameText:
		return 13
	case theme.SizeNameInlineIcon:
		return 18
	}
	return t.Theme.Size(name)
}

func actionControl(b *widget.Button) fyne.CanvasObject {
	if runtime.GOOS == "darwin" {
		return b
	}
	control := container.NewThemeOverride(b, actionTheme{fyne.CurrentApp().Settings().Theme()})
	if b.Importance == widget.LowImportance {
		return control
	}
	width := float32(30)
	if b.Text != "" {
		width = max(70, control.MinSize().Width+14)
	}
	if b.Importance == widget.HighImportance {
		return minimum(width+2, 32, control)
	}
	body := minimum(width, 30, control)
	frame := canvas.NewRectangle(colors.border)
	frame.CornerRadius = 5
	return container.NewStack(frame, inset(1, 1, 1, 1, body))
}
