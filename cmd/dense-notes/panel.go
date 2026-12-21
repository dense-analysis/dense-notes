package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Keep the title, content and actions on the same inset. Only the body
// scrolls, so the primary action stays reachable on short windows.
type panel struct {
	*widget.PopUp
	footer   *fyne.Container
	closed   func()
	previous func(*fyne.KeyEvent)
}

func newPanel(w fyne.Window, title string, body fyne.CanvasObject) *panel {
	gap := buttonMargin - theme.Padding()
	header := inset(0, gap, 0, 0, heading(title, 19, colors.ink))
	footer := container.NewStack()
	content := container.NewBorder(header, inset(gap, 0, 0, 0, footer), nil, nil, body)
	return &panel{
		PopUp:  widget.NewModalPopUp(inset(16, 16, 20, 20, content), w.Canvas()),
		footer: footer,
	}
}

func (p *panel) actions(items ...fyne.CanvasObject) {
	for i, obj := range items {
		if b, ok := obj.(*widget.Button); ok {
			items[i] = actionControl(b)
		}
	}
	p.footer.Add(buttonRow(items...))
}

func (p *panel) Show() {
	p.PopUp.Show()
	top := p.Canvas.Overlays().Top()
	p.previous = p.Canvas.OnTypedKey()
	p.Canvas.SetOnTypedKey(func(e *fyne.KeyEvent) {
		if e.Name == fyne.KeyEscape && p.Canvas.Overlays().Top() == top {
			p.Hide()
		} else if p.previous != nil {
			p.previous(e)
		}
	})
}

func (p *panel) Hide() {
	p.Canvas.SetOnTypedKey(p.previous)
	p.PopUp.Hide()
	if p.closed != nil {
		p.closed()
	}
}
