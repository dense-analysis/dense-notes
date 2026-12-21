package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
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
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"
)

func (d *document) pickImage() {
	id, text, at := d.ui.selected.ID, d.ui.selected.Text, d.cursor()
	if id == "" || d.importing {
		return
	}
	d.ui.choosePath(chooseImage, func(path string) {
		if id == d.ui.selected.ID && text == d.ui.selected.Text {
			d.addImages(at, []fyne.URI{storage.NewFileURI(path)})
		}
	})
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
	cancelled bool
	block     markdown.Block
	picture   *canvas.Image
	status    *widget.Label
	loaded    bool
	view      *blockView
	corners   []*pictureCorner
	drag      *pictureDrag
	hover     bool
}

func (v *blockView) newPicture(block markdown.Block) *notePicture {
	p := &notePicture{view: v, block: block, picture: canvas.NewImageFromImage(nil), status: caption("Loading image…")}
	p.ExtendBaseWidget(p)
	if block.Kind == "mermaid" {
		p.block.Width = 100
		p.status.SetText("Drawing diagram…")
	} else if v.editor != nil {
		p.addCorners()
	}
	p.status.Alignment = fyne.TextAlignCenter
	p.picture.FillMode = canvas.ImageFillContain
	// Scale the existing preview with the graphics driver. Avoid filtering
	// the whole bitmap on the CPU for each intermediate editor width.
	p.picture.ScaleMode = canvas.ImageScaleFastest
	return p
}

func (p *notePicture) MinSize() fyne.Size {
	if p.picture.Image == nil {
		return fyne.NewSize(1, max(36, p.status.MinSize().Height))
	}
	b := p.picture.Image.Bounds()
	width := p.Size().Width * float32(p.width()) / 100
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

func (p *notePicture) Tapped(e *fyne.PointEvent) {
	p.open(e.Position, 0)
}

func (p *notePicture) Scrolled(e *fyne.ScrollEvent) {
	if controlHeld() && p.picture.Image != nil && e.Scrolled.DY != 0 && p.contains(e.Position) {
		p.open(e.Position, e.Scrolled.DY)
		return
	}
	p.view.scroll.Scrolled(e)
}

func (p *notePicture) open(point fyne.Position, dy float32) {
	d := p.view.editor
	if !p.loaded {
		return
	}
	if d != nil && (d.rendered[p.block.Start].view != p || d.ui.w.Canvas().Overlays().Top() != nil) {
		return
	}
	var view *zoomView
	if p.block.Kind == "mermaid" && d != nil {
		view = d.showDiagram(p)
	} else if p.picture.Image != nil || d != nil {
		view = p.view.showPicture(p)
	}
	if view != nil && dy > 0 {
		// Open centered on the area under the pointer in the inline preview.
		view.zoom(wheelScale(dy))
		at := point.Subtract(p.picture.Position())
		preview, full, window := p.picture.Size(), view.MinSize(), view.scroll.Size()
		view.scroll.ScrollToOffset(fyne.NewPos(
			at.X/preview.Width*full.Width-window.Width/2,
			at.Y/preview.Height*full.Height-window.Height/2))
	}
}

func pictureSource(block markdown.Block) string {
	if block.Kind == "mermaid" {
		return block.Runs[0].Text
	}
	return block.Image
}

func (p *notePicture) source() string { return pictureSource(p.block) }

// Cached block offsets change whenever an earlier line grows or shrinks.
// Match previews by content within this note, in occurrence order. Each
// occurrence owns its widget and the new block supplies the current offsets.
type previewKey struct{ kind, source string }
type picturePool map[previewKey][]*notePicture

func pictureRows(rows []fyne.CanvasObject, rendered map[int]renderedBlock) picturePool {
	var pool picturePool
	for _, row := range rows {
		if p, ok := row.(*notePicture); ok && rendered[p.block.Start].view == p {
			if pool == nil {
				pool = make(picturePool)
			}
			k := previewKey{p.block.Kind, p.source()}
			pool[k] = append(pool[k], p)
		}
	}
	return pool
}

func (pool picturePool) take(block markdown.Block) *notePicture {
	key := previewKey{block.Kind, pictureSource(block)}
	rows := pool[key]
	if len(rows) == 0 {
		return nil
	}
	pool[key] = rows[1:]
	p := rows[0]
	p.block = block
	if block.Kind == "mermaid" {
		p.block.Width = 100
	}
	return p
}

func (p *notePicture) display(bitmap image.Image, err error) {
	p.loaded = true
	if bitmap != nil {
		p.status.Hide()
		p.picture.Image = bitmap
		p.picture.Refresh()
		p.Refresh()
	} else if p.block.Kind == "mermaid" {
		p.status.Truncation = fyne.TextTruncateOff
		p.status.Wrapping = fyne.TextWrapWord
		p.status.Alignment = fyne.TextAlignLeading
		p.status.TextStyle.Monospace = true
		message := "Mermaid preview unavailable"
		if err != nil {
			message = err.Error()
		}
		if p.view.editor != nil {
			message += ". Click to edit."
		}
		p.status.SetText(message + "\n" + p.source())
	} else {
		p.status.SetText("Image unavailable")
	}
}

// Decode one preview at a time. Check the current block list on delivery
// so a slow decode can never paint into another note or a removed block.
func (d *blockView) loadNextPreview() {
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
				if len(d.column.Objects) == 0 {
					return
				}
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

func (d *document) showDiagram(p *notePicture) *zoomView {
	edit := func() {
		if d.rendered[p.block.Start].view == p {
			d.edit(p.block.Runs[0].Start)
		}
	}
	if p.picture.Image == nil {
		edit()
		return nil
	}
	view, content := zoomPreview(p.picture.Image)
	viewer := newPanel(d.ui.w, "Mermaid diagram", content)
	source := widget.NewButton("Edit source", func() {
		viewer.Hide()
		edit()
	})
	done := widget.NewButton("Done", viewer.Hide)
	done.Importance = widget.HighImportance
	// Copy the exact preview at its original resolution, independent of
	// the current zoom and viewport. Do not modify the Markdown.
	view.copyImage = func() {
		var data bytes.Buffer
		err := png.Encode(&data, view.image.Image)
		if err == nil {
			err = d.writeImage("Mermaid diagram", markdown.DiagramHTML(data.Bytes()), data.Bytes())
		}
		if err != nil {
			dialog.ShowError(err, d.ui.w)
		} else {
			d.ui.w.Canvas().Focus(view)
		}
	}
	copyImage := widget.NewButton("Copy image", view.copyImage)
	viewer.actions(copyImage, source, layout.NewSpacer(), done)
	size := d.ui.w.Canvas().Size()
	viewer.Resize(fyne.NewSize(size.Width-32, size.Height-32))
	viewer.Show()
	view.activate(d.ui.w.Canvas(), viewer.Hide, nil)
	return view
}

func (v *blockView) showPicture(p *notePicture) *zoomView {
	var content fyne.CanvasObject = widget.NewLabel("This image is unavailable. Try syncing again.")
	var view *zoomView
	if p.picture.Image != nil {
		view, content = zoomPreview(p.picture.Image)
	}
	title := "Image"
	if p.block.Kind == "mermaid" {
		title = "Mermaid diagram"
	}
	viewer := newPanel(v.ui.w, title, content)
	done := widget.NewButton("Done", viewer.Hide)
	done.Importance = widget.HighImportance
	var remove func()
	valid := func() bool { return true }
	if d := v.editor; d != nil {
		id, text := d.ui.selected.ID, d.ui.selected.Text
		start := d.position(p.block.Start)
		end := start + p.block.End - p.block.Start
		valid = func() bool { return id == d.ui.selected.ID && text == d.ui.selected.Text }
		remove = func() {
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
		}
		viewer.actions(widget.NewButton("Remove from note", remove), layout.NewSpacer(), done)
	} else {
		viewer.actions(layout.NewSpacer(), done)
	}
	if p.picture.Image != nil {
		size := v.ui.w.Canvas().Size()
		viewer.Resize(fyne.NewSize(size.Width-32, size.Height-32))
		if b := p.picture.Image.Bounds(); p.block.Kind == "image" && max(b.Dx(), b.Dy()) >= 1280 {
			path := p.block.Image
			// Keep large bitmaps out of the note. The viewer can use more
			// detail, particularly for screenshots with small text.
			closed := false
			viewer.closed = func() { closed = true }
			v.background(func() {
				data, err := v.ui.book.Image(path)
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
	if view != nil {
		view.activate(v.ui.w.Canvas(), viewer.Hide, remove)
	}
	return view
}
