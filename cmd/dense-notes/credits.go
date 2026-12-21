package main

import (
	"net/url"
	"strings"

	densenotes "dense.notes"
	"dense.notes/packages/icons"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

func creditText(s string) *widget.Label {
	text := widget.NewLabel(s)
	text.Wrapping = fyne.TextWrapWord
	text.Selectable = true
	return text
}

// Use the shared notice, including its release-stamped version and exact
// upstream revision. Only reflow paragraphs here, never the license itself.
func credits() fyne.CanvasObject {
	_, notice, _ := strings.Cut(densenotes.Notice, "\n\n")
	logo := canvas.NewImageFromResource(icons.Resource("logo"))
	logo.SetMinSize(fyne.NewSquareSize(48))
	logo.FillMode = canvas.ImageFillContain
	name := container.NewVBox(heading("Dense Notes", 21, colors.ink),
		formText(hint("Version "+densenotes.Version())))
	about := container.New(layout.NewCustomPaddedVBoxLayout(12),
		container.NewHBox(logo, inset(0, 0, 9, 0, name)), widget.NewSeparator())
	for _, part := range strings.Split(strings.TrimSpace(notice), "\n\n") {
		if link, ok := strings.CutPrefix(part, "Upstream source\n"); ok {
			if u, err := url.Parse(link); err == nil {
				about.Add(widget.NewHyperlink("Standard Notes upstream source", u))
				continue
			}
		}
		if strings.HasPrefix(part, "You may redistribute") {
			about.Add(widget.NewSeparator())
			about.Add(heading("License", 16, colors.ink))
		}
		about.Add(formText(creditText(strings.ReplaceAll(part, "\n", " "))))
	}
	return about
}

func (ui *notesWindow) showLicense() {
	size := ui.w.Canvas().Size()
	about := credits()
	scroll := container.NewVScroll(about)
	scroll.SetMinSize(fyne.NewSize(340, 120))
	d := newPanel(ui.w, "Credits and license", formSection(scroll))
	show := widget.NewButton("View full license", nil)
	show.OnTapped = func() {
		if scroll.Content == about {
			scroll.Content = creditText(densenotes.License)
			show.SetText("Back to credits")
		} else {
			scroll.Content = about
			show.SetText("View full license")
		}
		scroll.Refresh()
		scroll.ScrollToTop()
	}
	d.actions(show, layout.NewSpacer(), widget.NewButton("Close", d.Hide))
	d.Resize(fyne.NewSize(min(620, size.Width-64), min(626, size.Height-64)))
	d.Show()
}
