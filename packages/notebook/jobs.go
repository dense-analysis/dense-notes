package notebook

import (
	"context"
	"sync"
	"time"

	"dense.notes/packages/secret"
)

type Status struct {
	Version int64
	Git     string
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
	return Status{b.version, b.git.get()}
}

func (b *Book) Start() {
	b.start(gitSchedule)
}

func (b *Book) start(gitTiming schedule) {
	go b.git.loop(gitTiming, func() (bool, error) {
		// The timer keeps running even without a repository or network.
		b.mu.Lock()
		if b.closed {
			b.mu.Unlock()
			return false, nil
		}
		err := b.pruneTrash(time.Now())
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
}

func (b *Book) Run() {
	b.git.notify(true)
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
	if b.unlock != nil {
		_ = b.unlock()
	}
}

func OpenApp(dir string, password *secret.SecretString, setup bool) (*Book, error) {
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
	b.Start()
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
