package main

import (
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dense.notes/packages/diagrams"
	"dense.notes/packages/markdown"
	"dense.notes/packages/pictures"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"
)

func (d *document) pickImage() {
	id, text, at := d.ui.selected.ID, d.ui.selected.Text, d.cursor()
	if id == "" || d.importing {
		return
	}
	picker := dialog.NewFileOpen(func(file fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, d.ui.w)
			return
		}
		if file == nil {
			return
		}
		uri := file.URI()
		file.Close()
		if id == d.ui.selected.ID && text == d.ui.selected.Text {
			d.addImages(at, []fyne.URI{uri})
		}
	}, d.ui.w)
	picker.SetFilter(storage.NewExtensionFileFilter([]string{
		".jpg", ".jpeg", ".jpe", ".jfif", ".png", ".gif", ".webp", ".bmp", ".tif", ".tiff",
	}))
	picker.SetTitleText("Insert image")
	picker.SetConfirmText("Insert")
	picker.Show()
}

func (d *document) dropImages(pos fyne.Position, files []fyne.URI) {
	if d.ui.w.Canvas().Overlays().Top() != nil || !d.ui.editor.Visible() || d.ui.selected.ID == "" {
		return
	}
	// GLFW ignores wl_data_device.motion, so Fyne supplies the pointer
	// position from *before* the drag. Treat the active note as the window
	// drop target on native Wayland only. XWayland has real coordinates.
	wayland := false
	if native, ok := d.ui.w.(driver.NativeWindow); ok {
		native.RunNative(func(ctx any) { _, wayland = ctx.(driver.WaylandWindowContext) })
	}
	if wayland {
		at := d.to // Keep tables, fenced blocks and inline markup intact.
		if d.source {
			at = d.cursor()
		}
		d.addImages(at, files)
		return
	}
	position := fyne.CurrentApp().Driver().AbsolutePositionForObject
	inside := func(o fyne.CanvasObject) bool {
		delta := pos.Subtract(position(o))
		return delta.X >= 0 && delta.Y >= 0 && delta.X < o.Size().Width && delta.Y < o.Size().Height
	}
	if !inside(d.ui.editor) {
		return
	}
	at := d.cursor()
	if !d.source && inside(d.scroll) {
		// Drop below the target paragraph, including when it is a table.
		at = len(d.ui.selected.Text)
		if inside(d.active) {
			at = d.to
		}
		for _, row := range d.rendered {
			if inside(row.view) {
				at = d.position(row.block.End)
				break
			}
		}
	}
	d.addImages(at, files)
}

func readPicture(uri fyne.URI) ([]byte, error) {
	if uri.Scheme() != "file" || uri.Authority() != "" || strings.HasPrefix(uri.Path(), "//") || !filepath.IsAbs(localPath(uri)) {
		return nil, errors.New("choose an image from a local file")
	}
	path := localPath(uri)
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("choose an image file")
	}
	if info.Size() > pictures.MaxBytes {
		return nil, errors.New("choose an image no larger than 20 MiB")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, pictures.MaxBytes+1))
}

func (d *document) addImages(at int, files []fyne.URI) {
	id, text := d.ui.selected.ID, d.ui.selected.Text
	if id == "" || d.importing || len(files) == 0 || !d.ui.retrySave() {
		return
	}
	d.importing = true
	progress := widget.NewProgressBar()
	progress.Max = float64(len(files))
	busy := dialog.NewCustomWithoutButtons("Adding images…", minimum(260, 16, progress), d.ui.w)
	busy.Show()
	d.background(func() {
		// Only one file's bytes are needed at any time. A bad file should
		// not prevent the rest of a multi-file drop from being attached.
		var paths []string
		var failure error
		for i, uri := range files {
			data, err := readPicture(uri)
			if err == nil {
				var path string
				path, err = d.ui.book.AddImage(data)
				if err == nil {
					paths = append(paths, path)
				}
			}
			if err != nil && failure == nil {
				failure = fmt.Errorf("%s: %w", uri.Name(), err)
			}
			fyne.Do(func() { progress.SetValue(float64(i + 1)) })
		}
		fyne.Do(func() {
			d.importing = false
			busy.Hide()
			if d.ui.selected.ID != id || d.ui.selected.Text != text {
				dialog.ShowInformation("Note changed", "Drop the images into the note again.", d.ui.w)
				return
			}
			next := text
			first := -1
			for _, path := range paths {
				edit := markdown.InsertImage(next, at, at, path)
				next, at = edit.Text, edit.End
				if first < 0 {
					first = edit.Start
				}
			}
			if first >= 0 {
				d.changePicture(next, first)
			}
			if failure != nil {
				dialog.ShowError(failure, d.ui.w)
			}
		})
	})
}

func (d *document) changePicture(text string, start int) {
	d.lastEdit = time.Time{}
	d.record(text, true)
	d.lastEdit = time.Time{}
	if d.source {
		d.place(start, false)
		d.reveal()
	} else {
		d.place(len(text), true)
		if row, ok := d.rendered[start]; ok {
			y := row.view.Position().Y
			if y < d.scroll.Offset.Y || y > d.scroll.Offset.Y+d.scroll.Size().Height-60 {
				d.scroll.ScrollToOffset(fyne.NewPos(0, y))
			}
		}
	}
	d.ui.focusBody()
}

// Only previews live in the editor. Zooming or resizing never changes
// the original file, and the inline height follows the note pane's width.
type notePicture struct {
	widget.BaseWidget
	block   markdown.Block
	picture *canvas.Image
	status  *widget.Label
	loaded  bool
	doc     *document
}

func (d *document) newPicture(block markdown.Block) *notePicture {
	p := &notePicture{doc: d, block: block, picture: canvas.NewImageFromImage(nil), status: caption("Loading image…")}
	p.ExtendBaseWidget(p)
	if block.Kind == "mermaid" {
		p.block.Width = 100
		p.status.SetText("Drawing diagram…")
	}
	p.status.Alignment = fyne.TextAlignCenter
	p.picture.FillMode = canvas.ImageFillContain
	return p
}

func (p *notePicture) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(p.picture, p.status))
}

func (p *notePicture) MinSize() fyne.Size {
	if p.picture.Image == nil {
		return fyne.NewSize(1, max(36, p.status.MinSize().Height))
	}
	b := p.picture.Image.Bounds()
	width := p.Size().Width * float32(p.block.Width) / 100
	height := width * float32(b.Dy()) / float32(b.Dx())
	return fyne.NewSize(1, min(4096, max(1, height)))
}

func (p *notePicture) Resize(size fyne.Size) {
	changed := size.Width != p.Size().Width
	p.BaseWidget.Resize(size)
	if changed {
		canvas.Refresh(p)
	}
}

func (p *notePicture) Cursor() desktop.Cursor { return desktop.PointerCursor }

func (p *notePicture) Tapped(*fyne.PointEvent) {
	if p.loaded && p.doc.rendered[p.block.Start].view == p {
		if p.block.Kind == "mermaid" {
			p.doc.showDiagram(p)
		} else {
			p.doc.showPicture(p)
		}
	}
}

func (p *notePicture) source() string {
	if p.block.Kind == "mermaid" {
		return p.block.Runs[0].Text
	}
	return p.block.Image
}

func (p *notePicture) display(bitmap image.Image, err error) {
	p.loaded = true
	if bitmap != nil {
		p.status.Hide()
		p.picture.Image = bitmap
		p.picture.Refresh()
	} else if p.block.Kind == "mermaid" {
		p.status.Truncation = fyne.TextTruncateOff
		p.status.Wrapping = fyne.TextWrapWord
		p.status.Alignment = fyne.TextAlignLeading
		p.status.TextStyle.Monospace = true
		message := "Mermaid preview unavailable"
		if err != nil {
			message = err.Error()
		}
		p.status.SetText(message + ". Click to edit.\n" + p.source())
	} else {
		p.status.SetText("Image unavailable")
	}
}

// Decode one preview at a time. Check the current block list on delivery
// so a slow decode can never paint into another note or a removed block.
func (d *document) loadNextPreview() {
	if d.previewing {
		return
	}
	for _, row := range d.column.Objects {
		p, ok := row.(*notePicture)
		if !ok || p.loaded {
			continue
		}
		kind, source := p.block.Kind, p.source()
		d.previewing = true
		d.background(func() {
			var bitmap image.Image
			var err error
			if kind == "mermaid" {
				bitmap, err = diagrams.Render(source)
			} else if data, err := d.ui.book.Image(source); err == nil {
				bitmap, _ = pictures.Thumbnail(data, 1280)
			}
			fyne.Do(func() {
				d.previewing = false
				for _, row := range d.column.Objects {
					if view, ok := row.(*notePicture); ok && view.block.Kind == kind && view.source() == source {
						view.display(bitmap, err)
					}
				}
				d.scroll.Refresh()
				d.loadNextPreview()
			})
		})
		return
	}
}

func (d *document) showDiagram(p *notePicture) {
	edit := func() {
		if d.rendered[p.block.Start].view == p {
			d.edit(p.block.Runs[0].Start)
		}
	}
	if p.picture.Image == nil {
		edit()
		return
	}
	_, content := zoomPreview(p.picture.Image, caption("Drag to pan when zoomed in"))
	viewer := dialog.NewCustomWithoutButtons("Mermaid diagram", content, d.ui.w)
	source := widget.NewButton("Edit source", func() {
		viewer.Hide()
		edit()
	})
	done := widget.NewButton("Done", viewer.Hide)
	done.Importance = widget.HighImportance
	viewer.SetButtons([]fyne.CanvasObject{source, done})
	size := d.ui.w.Canvas().Size()
	viewer.Resize(fyne.NewSize(size.Width-32, size.Height-32))
	viewer.Show()
}

func (d *document) showPicture(p *notePicture) {
	id, text := d.ui.selected.ID, d.ui.selected.Text
	start := d.position(p.block.Start)
	end := start + p.block.End - p.block.Start
	valid := func() bool { return id == d.ui.selected.ID && text == d.ui.selected.Text }
	percent := widget.NewLabel("")
	slider := widget.NewSlider(1, 100)
	slider.OnChanged = func(value float64) { percent.SetText(fmt.Sprintf("%d%%", int(value))) }
	slider.SetValue(float64(p.block.Width))
	var content fyne.CanvasObject = widget.NewLabel("This image is unavailable. Try syncing again.")
	var view *zoomView
	if p.picture.Image != nil {
		bar := container.NewBorder(nil, nil, widget.NewLabel("Width in note"), minimum(46, 0, percent), slider)
		view, content = zoomPreview(p.picture.Image, bar)
	}
	viewer := dialog.NewCustomWithoutButtons("Image", content, d.ui.w)
	remove := widget.NewButton("Remove from note", func() {
		viewer.Hide()
		if !valid() {
			return
		}
		if strings.HasPrefix(text[end:], "\n\n") {
			end += 2
		} else if strings.HasSuffix(text[:start], "\n\n") {
			start -= 2
		}
		d.changePicture(text[:start]+text[end:], start)
	})
	done := widget.NewButton("Done", func() {
		viewer.Hide()
		width := int(slider.Value)
		if valid() && width != p.block.Width {
			edit := markdown.ResizeImage(text, start, width)
			d.changePicture(edit.Text, start)
		}
	})
	done.Importance = widget.HighImportance
	viewer.SetButtons([]fyne.CanvasObject{remove, done})
	if p.picture.Image != nil {
		size := d.ui.w.Canvas().Size()
		viewer.Resize(fyne.NewSize(size.Width-32, size.Height-32))
		if b := p.picture.Image.Bounds(); max(b.Dx(), b.Dy()) >= 1280 {
			// Keep large bitmaps out of the note. The viewer can use more
			// detail, particularly for screenshots with small text.
			closed := false
			viewer.SetOnClosed(func() { closed = true })
			d.background(func() {
				data, err := d.ui.book.Image(p.block.Image)
				if err != nil {
					return
				}
				bitmap, err := pictures.Thumbnail(data, 4096)
				if err == nil {
					fyne.Do(func() {
						if !closed && valid() {
							view.image.Image = bitmap
							view.image.Refresh()
						}
					})
				}
			})
		}
	}
	viewer.Show()
}
