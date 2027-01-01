package main

import (
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"

	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func field(value, hint string) *widget.Entry {
	entry := widget.NewEntry()
	entry.SetPlaceHolder(hint)
	entry.SetText(value)
	return entry
}

func hint(value string) *widget.Label {
	label := caption(value)
	label.Truncation = fyne.TextTruncateOff
	label.Wrapping = fyne.TextWrapWord
	return label
}

// Labels already have inner padding. Let the form control the spacing
// so that labels, fields and supporting text have the same left edge.
func formText(label *widget.Label) fyne.CanvasObject {
	pad := theme.InnerPadding()
	return inset(-pad, -pad, -pad, 0, label)
}

func formSection(body fyne.CanvasObject) fyne.CanvasObject {
	bg := canvas.NewRectangle(colors.paper)
	bg.StrokeWidth, bg.StrokeColor, bg.CornerRadius = 1, colors.divider, 6
	return container.NewStack(bg, inset(16, 16, 16, 16, body))
}

func shortcuts() fyne.CanvasObject {
	mod := "Ctrl+"
	if runtime.GOOS == "darwin" {
		mod = "⌘"
	}
	keys := container.NewGridWithColumns(2)
	for _, action := range [][2]string{{"N", "New note"}, {"F", "Search"}, {"E", "Toggle Markdown"}, {"S", "Sync now"}} {
		key := canvas.NewText(mod+action[0], colors.neutral)
		key.TextSize = theme.CaptionTextSize()
		name := canvas.NewText(action[1], colors.ink)
		name.TextSize = key.TextSize
		keys.Add(buttonRow(key, name))
	}
	return container.New(layout.NewCustomPaddedVBoxLayout(8), heading("Keyboard shortcuts", 14, colors.ink), keys)
}

type captureControl struct {
	set     func(bool) error
	blocked bool
}

func (c *captureControl) apply(block bool) error {
	if c.set == nil || block == c.blocked {
		return nil
	}
	if err := c.set(block); err != nil {
		return err
	}
	c.blocked = block
	return nil
}

func (ui *notesWindow) saveSettings(next notebook.Settings) error {
	// Enable protection first, but never lift it for a rejected save.
	if next.BlockScreenCapture {
		if err := ui.capture.apply(true); err != nil {
			return err
		}
	}
	// Trash cleanup can fail after writing. Match the saved preference
	// even when Configure returns an error.
	err := ui.book.Configure(next)
	saved := ui.book.Settings()
	if !saved.BlockScreenCapture {
		if releaseErr := ui.capture.apply(false); releaseErr != nil {
			saved.BlockScreenCapture = true
			return errors.Join(err, releaseErr, ui.book.Configure(saved))
		}
	}
	return err
}

type gitFields struct {
	form              *fyne.Container
	repo, branch, key *widget.Entry
}

func newGitFields(w fyne.Window, next notebook.Settings) *gitFields {
	repo := field(next.Repository, "git@host:owner/notes.git")
	branch := field(next.Branch, "main")
	key := field(next.KeyPath, "~/.ssh/id_ed25519")
	browse := button("Browse", "folder", func() {
		chooseSSHKey.choose(w, key.SetText)
	})
	browse.Importance = widget.MediumImportance
	keyRow := container.NewBorder(nil, nil, nil, trailingAction(actionControl(browse)), key)
	inputRow := func(text string, control fyne.CanvasObject) fyne.CanvasObject {
		return container.New(layout.NewCustomPaddedVBoxLayout(4), heading(text, 13, colors.ink), control)
	}
	form := container.New(layout.NewCustomPaddedVBoxLayout(12),
		inputRow("SSH repository", repo),
		inputRow("Branch", branch),
		inputRow("Private key", keyRow),
		formText(hint("Choose a dedicated SSH key without a passphrase. The first connection remembers the host.")),
	)
	return &gitFields{form, repo, branch, key}
}

func (g *gitFields) update(next *notebook.Settings) {
	next.Repository = g.repo.Text
	next.Branch = g.branch.Text
	next.KeyPath = strings.TrimSpace(g.key.Text)
}

func (u *unlockWindow) setupGit(b *notebook.Book, done func()) {
	w := u.w
	fields := newGitFields(w, b.Settings())
	status := widget.NewLabel("")
	status.Wrapping = fyne.TextWrapWord
	status.Importance = widget.DangerImportance
	save := widget.NewButton("Save and continue", func() {
		if strings.TrimSpace(fields.repo.Text) == "" {
			status.SetText("Enter an SSH repository or skip for now.")
			w.Canvas().Focus(fields.repo)
			return
		}
		next := b.Settings()
		fields.update(&next)
		if err := b.Configure(next); err != nil {
			status.SetText(err.Error())
			return
		}
		done()
	})
	save.Importance = widget.HighImportance
	form := container.New(layout.NewCustomPaddedVBoxLayout(12),
		startupHeader("Set up Git sync"),
		formText(hint("Your notebook is saved on this device. You can set up sync now or later in Settings. Use a private repository and the same notebook password on every device.")),
		fields.form, formText(status),
		buttonRow(layout.NewSpacer(), widget.NewButton("Skip for now", done), save),
	)
	w.SetContent(container.NewCenter(minimum(396, 0, form)))
	sizeUnlockWindow(w, fyne.NewSize(510, 490))
	w.Canvas().Focus(fields.repo)
}

func (ui *notesWindow) settings() {
	next := ui.book.Settings()
	fields := newGitFields(ui.w, next)
	days := field(strconv.Itoa(next.TrashDays), strconv.Itoa(notebook.DefaultTrashDays))
	help := func(value string) fyne.CanvasObject { return formText(hint(value)) }
	git := container.New(layout.NewCustomPaddedVBoxLayout(12),
		heading("Git sync", 17, colors.ink),
		help("Use a private repository and the same notebook password on each device. Leave the address blank to work offline."),
		fields.form,
	)
	if next.Repository != "" {
		ui.details = hint("")
		ui.details.Selectable = true
		ui.setSyncStatus(ui.book.Status().Git)
		git.Add(formText(ui.details))
	}
	path := hint(ui.book.Folder())
	path.Selectable = true
	trash := container.NewBorder(nil, nil, heading("Trash retention (days)", 14, colors.ink), minimum(72, 0, days))
	local := container.New(layout.NewCustomPaddedVBoxLayout(12),
		heading("Local notes", 17, colors.ink),
		formText(path),
		container.New(layout.NewRowWrapLayoutWithCustomPadding(buttonGap, buttonGap),
			actionControl(ui.importButton), actionControl(ui.exportButton)),
		widget.NewSeparator(), trash,
		help("Minimum 1 day. Saving permanently deletes notes that have been in Trash longer than this limit."),
	)
	if ui.capture.set != nil {
		block := widget.NewCheck("Block screenshots and screen recordings", func(on bool) {
			next.BlockScreenCapture = on
		})
		block.SetChecked(next.BlockScreenCapture)
		local.Add(widget.NewSeparator())
		local.Add(block)
		local.Add(help("Windows hides this window from supported capture tools."))
	}
	local.Add(widget.NewSeparator())
	local.Add(shortcuts())
	if ui.unlockWarning != "" {
		local.Add(help(ui.unlockWarning))
	}
	size := ui.w.Canvas().Size()
	width := min(float32(1092), size.Width-88)
	var content *fyne.Container
	if width >= 700 {
		content = container.NewGridWithColumns(2, inset(0, 0, 0, 6, formSection(git)), inset(0, 0, 6, 0, formSection(local)))
	} else {
		content = container.New(layout.NewCustomPaddedVBoxLayout(12), formSection(git), formSection(local))
	}
	// Measure after wrapping the help and action rows at their actual width.
	content.Resize(fyne.NewSize(width, 400))
	scroll := container.NewVScroll(content)
	scroll.SetMinSize(fyne.NewSize(420, 130))
	d := newPanel(ui.w, "Settings", scroll)
	d.closed = func() {
		ui.details = nil
		ui.poll()
	}
	save := widget.NewButton("Save settings", func() {
		n, err := strconv.Atoi(strings.TrimSpace(days.Text))
		if err != nil || n < notebook.MinTrashDays {
			ui.w.Canvas().Focus(days)
			dialog.ShowError(fmt.Errorf("keep notes in Trash for at least one day"), ui.w)
			return
		}
		next.TrashDays = n
		fields.update(&next)
		if err := ui.saveSettings(next); err != nil {
			dialog.ShowError(err, ui.w)
			return
		}
		d.Hide()
	})
	save.Importance = widget.HighImportance
	credits := widget.NewButton("Credits and license", ui.showLicense)
	credits.Importance = widget.LowImportance
	d.actions(credits, layout.NewSpacer(), widget.NewButton("Cancel", d.Hide), save)
	height := d.MinSize().Height - scroll.MinSize().Height + content.MinSize().Height
	d.Resize(fyne.NewSize(width+40, min(size.Height-48, height)))
	d.Show()
}
