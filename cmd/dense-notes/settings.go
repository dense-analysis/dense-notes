package main

import (
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	densenotes "dense.notes"
	"dense.notes/packages/notebook"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

func setJobLabel(label *lineLabel, name, status string) {
	text := name + "   " + status
	if label.Text == text {
		return
	}
	label.Importance = widget.LowImportance
	if status != "" && status != "Off" && !strings.HasPrefix(status, "Updated ") && !strings.HasPrefix(status, "Working") {
		label.Importance = widget.DangerImportance
	}
	label.SetText(text)
}

type syncDetails struct {
	git, drive *widget.Label
}

func (s *syncDetails) update(status notebook.Status) {
	for label, value := range map[*widget.Label]string{s.git: status.Git, s.drive: status.Drive} {
		if label.Text != value {
			label.SetText(value)
		}
	}
}

func (ui *notesWindow) syncStatus() {
	settings := ui.book.Settings()
	offline := settings.Repository == "" && settings.Drive == ""
	size := ui.w.Canvas().Size()
	width := min(float32(424), size.Width-80)
	var content fyne.CanvasObject
	if offline {
		message := widget.NewLabel("Your notes are saved on this device. Open Settings to sync with Git or back up to Google Drive.")
		message.Wrapping = fyne.TextWrapWord
		message.Resize(fyne.NewSize(width, 1))
		content = minimum(width, 0, message)
	} else {
		ui.details = &syncDetails{git: widget.NewLabel(""), drive: widget.NewLabel("")}
		row := func(name string, label *widget.Label) fyne.CanvasObject {
			label.Wrapping, label.Selectable = fyne.TextWrapWord, true
			return container.NewBorder(nil, nil, minimum(148, 0, heading(name, 14, ink)), nil, label)
		}
		rows := container.New(layout.NewCustomPaddedVBoxLayout(buttonGap),
			row("Git sync", ui.details.git), widget.NewSeparator(), row("Google Drive backup", ui.details.drive))
		ui.poll()
		scroll := container.NewVScroll(rows)
		scroll.SetMinSize(fyne.NewSize(width, min(116, size.Height-156)))
		content = scroll
	}
	d := newPanel(ui.w, "Sync and backup", content)
	d.closed = func() { ui.details = nil }
	settingsButton := widget.NewButton("Open Settings", func() {
		d.Hide()
		ui.settings()
	})
	closeButton := widget.NewButton("Close", d.Hide)
	if offline {
		settingsButton.Importance = widget.HighImportance
		d.actions(layout.NewSpacer(), closeButton, settingsButton)
	} else {
		d.actions(settingsButton, layout.NewSpacer(), closeButton)
	}
	d.Show()
}

func field(value, hint string) *widget.Entry {
	entry := widget.NewEntry()
	entry.SetPlaceHolder(hint)
	entry.SetText(value)
	return entry
}

func (ui *notesWindow) showLicense() {
	text := widget.NewLabel(densenotes.Notice + "\n" + densenotes.License)
	text.Wrapping = fyne.TextWrapWord
	text.Selectable = true
	scroll := container.NewVScroll(text)
	scroll.SetMinSize(fyne.NewSize(530, min(450, ui.w.Canvas().Size().Height-130)))
	d := newPanel(ui.w, "Credits and license", scroll)
	d.actions(layout.NewSpacer(), widget.NewButton("Close", d.Hide))
	d.Show()
}

func hint(value string) *widget.Label {
	label := caption(value)
	label.Truncation = fyne.TextTruncateOff
	label.Wrapping = fyne.TextWrapWord
	return label
}

func localPath(u fyne.URI) string {
	p := u.Path()
	if runtime.GOOS == "windows" && len(p) > 2 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}

func (ui *notesWindow) settings() {
	next := ui.book.Settings()
	originalDrive := next.Drive
	repo := field(next.Repository, "git@host:owner/notes.git")
	branch := field(next.Branch, "main")
	key := field(next.KeyPath, "~/.ssh/id_ed25519")
	days := field(strconv.Itoa(next.TrashDays), strconv.Itoa(notebook.DefaultTrashDays))
	browse := button("Browse", "folder", func() {
		dialog.ShowFileOpen(func(file fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.ShowError(err, ui.w)
				return
			}
			if file == nil {
				return
			}
			defer file.Close()
			key.SetText(localPath(file.URI()))
		}, ui.w)
	})
	label := func(text string) fyne.CanvasObject { return inset(6, 2, 1, 0, heading(text, 13, ink)) }
	keyRow := container.NewBorder(nil, nil, nil, trailingAction(browse), key)
	git := container.NewVBox(
		heading("Git sync", 17, ink),
		hint("Use a private repository and the same notebook password on each device. Leave the address blank to work offline."),
		label("SSH repository"), repo,
		label("Branch"), branch,
		label("Private key"), keyRow,
		hint("Choose a dedicated SSH key without a passphrase. The first connection remembers the host."),
	)
	backup := ui.driveSettings(&next)
	trash := container.NewBorder(nil, nil, heading("Trash retention (days)", 15, ink), minimum(82, 0, days))
	other := container.NewVBox(
		backup,
		inset(10, 8, 0, 0, widget.NewSeparator()),
		trash,
		hint("Minimum 1 day. Older notes in Trash are permanently deleted when you save."),
		inset(10, 8, 0, 0, widget.NewSeparator()),
		heading("Local notes", 15, ink),
		container.New(layout.NewRowWrapLayoutWithCustomPadding(buttonGap, buttonGap), ui.importButton, ui.exportButton),
	)
	path := hint(ui.book.Folder())
	path.Selectable = true
	other.Add(path)
	if ui.unlockWarning != "" {
		other.Add(hint(ui.unlockWarning))
	}
	size := ui.w.Canvas().Size()
	var panels fyne.CanvasObject
	if size.Width >= 765 {
		panels = container.NewGridWithColumns(2, inset(0, 0, 0, 16, git), inset(0, 0, 16, 0, other))
	} else {
		panels = container.NewVBox(git, inset(10, 10, 0, 0, widget.NewSeparator()), other)
	}
	mod := "Ctrl"
	if runtime.GOOS == "darwin" {
		mod = "⌘"
	}
	keys := hint(fmt.Sprintf("%[1]s+N  New note        %[1]s+F  Search        %[1]s+E  Toggle Markdown        %[1]s+S  Sync now", mod))
	content := inset(2, 0, 0, 8, container.NewVBox(panels, inset(8, 2, 0, 0, widget.NewSeparator()), keys))
	width := min(float32(880), size.Width-80)
	content.Resize(fyne.NewSize(width, 400))
	scroll := container.NewVScroll(content)
	scroll.SetMinSize(fyne.NewSize(420, 130))
	d := newPanel(ui.w, "Settings", scroll)
	d.closed = func() {
		if originalDrive != next.Drive {
			// Save discards the old grant. Cancel discards the provisional
			// grant. ForgetDrive never removes the active connection.
			ui.forgetDrive(originalDrive)
			ui.forgetDrive(next.Drive)
		}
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
		next.Repository = repo.Text
		next.Branch = branch.Text
		next.KeyPath = strings.TrimSpace(key.Text)
		if err := ui.book.Configure(next); err != nil {
			dialog.ShowError(err, ui.w)
			return
		}
		d.Hide()
	})
	save.Importance = widget.HighImportance
	credits := widget.NewButton("Credits and license", ui.showLicense)
	credits.Importance = widget.LowImportance
	d.actions(credits, layout.NewSpacer(), widget.NewButton("Cancel", d.Hide), save)
	d.Resize(fyne.NewSize(width+40, min(size.Height-36, d.MinSize().Height-130+content.MinSize().Height+4)))
	d.Show()
}

func (ui *notesWindow) forgetDrive(target string) {
	if err := ui.book.ForgetDrive(target); err != nil {
		dialog.ShowError(err, ui.w)
	}
}

func (ui *notesWindow) driveSettings(next *notebook.Settings) fyne.CanvasObject {
	status := caption("")
	status.Selectable = true
	connect := widget.NewButton("Connect Google Drive", nil)
	off := widget.NewButton("Turn off", nil)
	set := func(account notebook.DriveAccount) {
		if next.Drive != account.Target {
			ui.forgetDrive(next.Drive)
		}
		next.Drive = account.Target
		status.SetText(account.Label)
		if account.Target == "" {
			connect.SetText("Connect Google Drive")
			off.Hide()
		} else {
			connect.SetText("Change destination")
			off.Show()
		}
	}
	connect.OnTapped = func() { ui.chooseDrive(set) }
	off.OnTapped = func() { set(notebook.DriveAccount{Label: "Off"}) }
	switch {
	case strings.HasPrefix(next.Drive, "folder:"):
		set(notebook.DriveAccount{Label: strings.TrimPrefix(next.Drive, "folder:"), Target: next.Drive})
	case strings.HasPrefix(next.Drive, "google-oauth:"):
		set(notebook.DriveAccount{Label: "Google Drive connected", Target: next.Drive})
	case strings.HasPrefix(next.Drive, "google-drive:"):
		set(notebook.DriveAccount{Label: "Google account selected", Target: next.Drive})
		target := next.Drive
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			accounts, _ := notebook.DriveAccounts(ctx)
			for _, a := range accounts {
				if a.Target == target {
					fyne.Do(func() {
						if next.Drive == target {
							status.SetText(a.Label)
						}
					})
				}
			}
		}()
	case next.Drive == "":
		set(notebook.DriveAccount{Label: "Off"})
	default:
		set(notebook.DriveAccount{Label: "Reconnect Google Drive to resume backups"})
	}
	return container.NewVBox(
		heading("Google Drive backup", 17, ink),
		hint("Optional. Save a daily ZIP of encrypted notes. Backups update automatically, even with Git turned off."),
		status, buttonRow(connect, off),
	)
}

func (ui *notesWindow) chooseDrive(set func(notebook.DriveAccount)) {
	if !notebook.DriveOAuthConfigured() {
		ui.systemDrive(set)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	status := hint("Sign in through your browser to back up encrypted ZIPs. Dense Notes creates its own folder in Google Drive.")
	status.Resize(fyne.NewSize(min(420, ui.w.Canvas().Size().Width-80), 1))
	d := newPanel(ui.w, "Connect Google Drive", minimum(status.Size().Width, 0, status))
	d.closed = cancel
	other := widget.NewButton("Other options", func() {
		d.Hide()
		ui.systemDrive(set)
	})
	other.Importance = widget.LowImportance
	connect := widget.NewButton("Sign in with Google", nil)
	connect.Importance = widget.HighImportance
	connect.OnTapped = func() {
		connect.Disable()
		other.Disable()
		status.SetText("Finish signing in through your browser. Return here to save your settings.")
		go func() {
			target, err := ui.book.ConnectDrive(ctx, func(raw string) error {
				u, err := url.Parse(raw)
				if err != nil {
					return err
				}
				return fyne.CurrentApp().OpenURL(u)
			})
			fyne.Do(func() {
				if ctx.Err() != nil {
					ui.forgetDrive(target)
					return
				}
				if err != nil {
					status.SetText(err.Error())
					connect.Enable()
					other.Enable()
					return
				}
				set(notebook.DriveAccount{Label: "Google Drive connected", Target: target})
				d.Hide()
			})
		}()
	}
	d.actions(other, layout.NewSpacer(), widget.NewButton("Cancel", d.Hide), connect)
	d.Show()
}

func (ui *notesWindow) systemDrive(set func(notebook.DriveAccount)) {
	ctx, stop := context.WithCancel(context.Background())
	options := container.New(layout.NewCustomPaddedVBoxLayout(buttonGap))
	view := container.NewVScroll(options)
	view.SetMinSize(fyne.NewSize(min(500, ui.w.Canvas().Size().Width-80), 76))
	var d *panel
	selectAccount := func(account notebook.DriveAccount) {
		set(account)
		d.Hide()
	}
	refresh := widget.NewButton("Refresh", nil)
	refresh.OnTapped = func() {
		refresh.Disable()
		options.Objects = []fyne.CanvasObject{hint("Looking for Google Drive…")}
		options.Refresh()
		go func() {
			timeout, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			accounts, err := notebook.DriveAccounts(timeout)
			fyne.Do(func() {
				if ctx.Err() != nil {
					return
				}
				refresh.Enable()
				options.RemoveAll()
				switch {
				case err != nil:
					options.Add(hint(err.Error()))
				case len(accounts) == 0:
					options.Add(hint("No connected Google Drive found."))
				default:
					for _, a := range accounts {
						b := widget.NewButton(a.Label, func() { selectAccount(a) })
						b.Alignment = widget.ButtonAlignLeading
						options.Add(b)
					}
				}
			})
		}()
	}
	description, signIn := ui.driveHelp()
	if !notebook.DriveOAuthConfigured() {
		description = "This build has no Google browser sign-in ID. " + description
	}
	folder := widget.NewButton("Choose Drive folder", func() {
		dialog.ShowFolderOpen(func(dir fyne.ListableURI, err error) {
			if err != nil {
				dialog.ShowError(err, ui.w)
				return
			}
			if dir != nil {
				path := localPath(dir)
				selectAccount(notebook.DriveAccount{Label: path, Target: "folder:" + path})
			}
		}, ui.w)
	})
	d = newPanel(ui.w, "Connect Google Drive", container.New(layout.NewCustomPaddedVBoxLayout(buttonGap), hint(description), buttonRow(signIn, refresh), view, widget.NewSeparator(), hint("You can also select a folder that Google Drive already syncs on this computer."), container.NewHBox(folder)))
	d.actions(layout.NewSpacer(), widget.NewButton("Cancel", d.Hide))
	d.closed = stop
	d.Show()
	refresh.OnTapped()
}
