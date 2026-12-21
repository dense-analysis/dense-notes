package notebook

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"dense.notes/packages/secret"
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
	done   chan struct{}
}

func newJob() *job {
	return &job{
		wake: make(chan struct{}, 1), manual: make(chan struct{}, 1),
		stop: make(chan struct{}), done: make(chan struct{}),
	}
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

type schedule struct {
	quiet, minimum time.Duration // Wait for a pause and space automatic runs.
	maxWait, poll  time.Duration // Bound continuous edits and idle polling.
}

var gitSchedule = schedule{
	quiet: 12 * time.Second, minimum: 30 * time.Second,
	maxWait: time.Minute, poll: 5 * time.Minute,
}
var driveSchedule = schedule{
	quiet: 15 * time.Second, maxWait: 10 * time.Minute, poll: 10 * time.Minute,
}

// Measure the next poll from completion. Edits can bring it forward, but
// continuous typing cannot postpone the first pending edit indefinitely.
// Only explicit requests and destination changes bypass a failed retry.
func (j *job) wait(s schedule, retry time.Duration) bool {
	finished := time.Now()
	next := s.poll
	if retry != 0 {
		next = retry
	}
	timer := time.NewTimer(next)
	defer timer.Stop()
	limit := finished.Add(next)
	for {
		select {
		case <-j.stop:
			return false
		case <-j.manual:
			return true
		case <-timer.C:
			return true
		case <-j.wake:
			if retry != 0 {
				continue
			}
			if deadline := time.Now().Add(s.maxWait); deadline.Before(limit) {
				limit = deadline
			}
			wait := min(time.Until(limit), max(s.quiet, s.minimum-time.Since(finished)))
			if wait <= 0 {
				return true
			}
			timer.Reset(wait)
		}
	}
}

func (j *job) loop(s schedule, run func() (bool, error)) {
	defer close(j.done)
	var retry time.Duration
	for {
		// This run will include all work queued before taking its snapshot.
		// Leave notifications arriving during the transfer for another pass.
		select {
		case <-j.wake:
		default:
		}
		select {
		case <-j.manual:
		default:
		}
		select {
		case <-j.stop:
			return
		default:
		}
		j.set("Working…")
		enabled, err := run()
		if err != nil {
			j.set(err.Error())
			retry = min(s.poll, max(time.Minute, 2*retry))
		} else {
			retry = 0
			if enabled {
				j.set("Updated " + time.Now().Format("15:04"))
			} else {
				j.set("Off")
			}
		}
		if !j.wait(s, retry) {
			return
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
	b.start(upload, gitSchedule)
}

func (b *Book) start(upload Upload, gitTiming schedule) {
	go b.git.loop(gitTiming, func() (bool, error) {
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
	go b.drive.loop(driveSchedule, func() (bool, error) {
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
	b.password.Destroy()
	b.password, b.notes, b.history = nil, nil, nil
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

func OpenApp(dir string, password *secret.SecretString, setup bool, upload Upload) (*Book, error) {
	b, err := openAppBook(dir, password, setup)
	if err == nil {
		b.Start(upload)
	}
	return b, err
}

func openAppBook(dir string, password *secret.SecretString, setup bool) (*Book, error) {
	b, err := Open(dir, password, setup)
	if err != nil {
		return nil, err
	}
	if setup || isPreviousWelcome(b.notes[welcomeID]) {
		// Failure to refresh an old example must never block access to
		// existing notes. The old guide stays intact for the next open.
		if err := b.writeWelcome(); err != nil && setup {
			b.Close()
			return nil, err
		}
	}
	return b, nil
}

// A fresh device has not fetched the branch yet, but both sides already
// know the original built-in guide. Use that one common ancestor to avoid
// reviving a deleted guide or treating the default text as a new edit.
func (b *Book) firstSyncBase(base, remote revision) map[string]Note {
	if base.hash.IsZero() && b.notes[welcomeID].ID != "" && remote.vault != nil {
		return map[string]Note{welcomeID: initialWelcome()}
	}
	return base.notes
}
