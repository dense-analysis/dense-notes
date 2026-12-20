package notebook

import (
	"archive/zip"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

type Status struct {
	Version    int64
	Git, Drive string
}

type job struct {
	mu     sync.Mutex
	status string
	wake   chan struct{}
	manual chan struct{}
	stop   chan struct{}
}

func newJob() *job {
	return &job{wake: make(chan struct{}, 1), manual: make(chan struct{}, 1), stop: make(chan struct{})}
}
func (j *job) set(msg string) { j.mu.Lock(); defer j.mu.Unlock(); j.status = msg }
func (j *job) get() string    { j.mu.Lock(); defer j.mu.Unlock(); return j.status }
func (j *job) notify(now bool) {
	ch := j.wake
	if now {
		ch = j.manual
	}
	select {
	case ch <- struct{}{}:
	default:
	}
}

// Each destination has its own goroutine. Edits coalesce until idle and any
// pending change that arrived during an upload schedules another pass.
func (j *job) loop(delay, period time.Duration, run func() (bool, error)) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	poll := time.NewTicker(period)
	defer poll.Stop()
	for {
		select {
		case <-j.stop:
			return
		case <-j.wake:
			timer.Reset(delay)
			continue
		case <-j.manual:
		case <-timer.C:
		case <-poll.C:
		}
		timer.Stop()
		select {
		case <-j.stop:
			return
		default:
		}
		j.set("Working…")
		enabled, err := run()
		switch {
		case err != nil:
			j.set(err.Error())
		case !enabled:
			j.set("Off")
		default:
			j.set("Updated " + time.Now().Format("15:04"))
		}
	}
}

func (b *Book) Status() Status {
	b.mu.Lock()
	defer b.mu.Unlock()
	return Status{b.version, b.git.get(), b.drive.get()}
}

type Upload func(target, path string) error

func (b *Book) Start(upload Upload) {
	b.start(upload, 3*time.Second, time.Minute)
}

func (b *Book) start(upload Upload, gitDelay, gitPeriod time.Duration) {
	go b.git.loop(gitDelay, gitPeriod, func() (bool, error) {
		// The timer keeps running even without a repository or network.
		b.mu.Lock()
		if b.closed {
			b.mu.Unlock()
			return false, nil
		}
		version := b.version
		err := b.pruneTrash(time.Now())
		if b.version != version {
			b.drive.notify(false)
		}
		s := b.settings
		b.mu.Unlock()
		if err != nil {
			return false, err
		}
		if s.Repository == "" {
			return false, nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		return true, b.syncGit(ctx, s)
	})
	go b.drive.loop(15*time.Second, 10*time.Minute, func() (bool, error) {
		s := b.Settings()
		if s.Drive == "" {
			return false, nil
		}
		return true, b.backup(s, upload)
	})
}

func (b *Book) Run() {
	b.git.notify(true)
	b.drive.notify(true)
}

func (b *Book) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.closed = true
	clear(b.password)
	b.password, b.notes = nil, nil
	b.vault, b.remote, b.gitCache = nil, nil, nil
	close(b.git.stop)
	close(b.drive.stop)
	if b.unlock != nil {
		_ = b.unlock()
	}
}

// Snapshot only note contents. Keys, Git metadata and settings stay out of the archive.
func (b *Book) backup(s Settings, upload Upload) error {
	if !validDrive(s.Drive) {
		return errors.New("choose a new Google Drive destination in Settings")
	}
	if upload == nil {
		return errors.New("Google Drive backup is unavailable on this device")
	}
	b.mu.Lock()
	v := b.vault
	b.mu.Unlock()
	if v == nil {
		return errClosed
	}
	notes := b.snapshot()
	if len(notes) == 0 {
		return errors.New("no notes to back up")
	}
	f, err := os.CreateTemp(b.dir, ".backup-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	w := zip.NewWriter(f)
	header, err := w.Create("notes/" + vaultFile)
	if err != nil {
		return err
	}
	if _, err = header.Write(v.header); err != nil {
		return err
	}
	for _, n := range notes {
		name := n.ID + ".md"
		entry, err := w.CreateHeader(&zip.FileHeader{Name: "notes/" + name, Method: zip.Store})
		if err != nil {
			return err
		}
		// Reuse authenticated ciphertext instead of spending another
		// random nonce on every note every ten minutes. A concurrent edit
		// or removal must not change the snapshot or leak arbitrary files.
		data, err := os.ReadFile(filepath.Join(b.Folder(), name))
		if err != nil || !v.matches(n, data) {
			data = v.seal(n)
		}
		if _, err = entry.Write(data); err != nil {
			return err
		}
	}
	if err = b.writeImages(w, slices.Collect(maps.Values(notes)), v, false); err != nil {
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if b.Settings().Drive != s.Drive {
		return errors.New("backup destination changed")
	}
	if err = upload(s.Drive, f.Name()); err != nil {
		return fmt.Errorf("backup failed: %w", err)
	}
	return nil
}

func OpenApp(dir, password string, setup bool, upload Upload) (*Book, error) {
	return openApp(dir, []byte(password), setup, upload)
}

func openApp(dir string, password []byte, setup bool, upload Upload) (*Book, error) {
	_, err := os.Stat(filepath.Join(dir, "notes"))
	first := errors.Is(err, os.ErrNotExist)
	b, err := openBook(dir, password, setup)
	if err != nil {
		return nil, err
	}
	if first {
		if err = b.write(initialWelcome()); err != nil {
			b.Close()
			return nil, err
		}
	}
	b.Start(upload)
	return b, nil
}

const welcomeID = "2e965580-4b54-4c25-97d6-bb7c12dd36ba"

//go:embed welcome.md
var welcome string

// Every installation starts with this exact note, including its timestamp.
func initialWelcome() Note {
	return Note{ID: welcomeID, Tags: []string{"Guide"}, Title: "Welcome to Dense Notes", Text: welcome, Updated: 1}
}

// A fresh device has not fetched the branch yet, but both sides already
// know the original built-in guide. Use that one common ancestor to avoid
// reviving a deleted guide or treating the default text as a new edit.
func (b *Book) firstSyncBase(base, remote revision) map[string]Note {
	if base.hash.IsZero() && b.notes[welcomeID].ID != "" && (remote.vault != nil || len(remote.notes) != 0) {
		return map[string]Note{welcomeID: initialWelcome()}
	}
	return base.notes
}
