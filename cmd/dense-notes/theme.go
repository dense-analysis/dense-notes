package main

import (
	"image/color"

	"dense.notes/packages/icons"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Palette adapted from Standard Notes' stylekit and navigation theme.
var (
	ink     = color.NRGBA{0x19, 0x19, 0x1c, 0xff}
	neutral = color.NRGBA{0x66, 0x6b, 0x74, 0xff}
	blue    = color.NRGBA{0x08, 0x6d, 0xd6, 0xff}
	divider = color.NRGBA{0xdf, 0xe1, 0xe4, 0xff}
	subtle  = color.NRGBA{0xf4, 0xf5, 0xf7, 0xff}
	sidebar = color.NRGBA{0xee, 0xef, 0xf1, 0xff}
)

type notesTheme struct {
	fyne.Theme
	entrySize float32
}

func (t notesTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameForeground:
		return ink
	case theme.ColorNamePlaceHolder, theme.ColorNameDisabled:
		return neutral
	case theme.ColorNamePrimary, theme.ColorNameHyperlink:
		return blue
	case theme.ColorNameInputBorder:
		return color.NRGBA{0xb8, 0xbf, 0xc9, 0xff}
	case theme.ColorNameShadow:
		return color.NRGBA{0, 0, 0, 0x1d}
	case theme.ColorNameSeparator:
		return divider
	case theme.ColorNameButton, theme.ColorNameHeaderBackground, theme.ColorNameInputBackground:
		return subtle
	case theme.ColorNameSelection:
		return color.NRGBA{0xb5, 0xd8, 0xff, 0xff}
	case theme.ColorNameBackground, theme.ColorNameOverlayBackground:
		return color.White
	}
	return t.Theme.Color(name, theme.VariantLight)
}

func (t notesTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNameInputBorder:
		// Fyne also uses this width for the text insertion caret.
		return 2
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
		return 6
	}
	return t.Theme.Size(name)
}

type editorTheme struct{ notesTheme }

func (t editorTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameInputBackground, theme.ColorNameInputBorder:
		return color.Transparent
	}
	return t.notesTheme.Color(name, variant)
}

func cleanEntry(entry fyne.CanvasObject, size float32) fyne.CanvasObject {
	return container.NewThemeOverride(entry, editorTheme{notesTheme{Theme: theme.LightTheme(), entrySize: size}})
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

func menuItem(label, symbol string, action func()) *fyne.MenuItem {
	item := fyne.NewMenuItem(label, action)
	item.Icon = icon(symbol)
	return item
}
