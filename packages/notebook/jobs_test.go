package notebook

import (
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// Keep the temporary SSH server and storage alive until the workers exit.
func startTestJobs(t *testing.T, b *Book, upload Upload) {
	t.Helper()
	b.start(upload, schedule{quiet: 10 * time.Millisecond, maxWait: time.Second, poll: 250 * time.Millisecond})
	t.Cleanup(func() {
		b.Close()
		<-b.git.done
		<-b.drive.done
	})
}

func TestGitCadence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		j := newJob()
		defer close(j.stop)
		var count atomic.Int32
		// A startup, several queued settings changes and a pending edit
		// before the worker starts should need only one SSH fetch.
		j.notify(false)
		j.notify(true)
		j.notify(true)
		go j.loop(gitSchedule, func() (bool, error) { count.Add(1); return true, nil })
		check := func(after time.Duration, want int) {
			t.Helper()
			time.Sleep(after)
			synctest.Wait()
			if calls := int(count.Load()); calls != want {
				t.Fatalf("after %v got %d syncs, want %d", after, calls, want)
			}
		}
		check(0, 1)
		check(5*time.Minute-time.Second, 1)
		check(time.Second, 2)
		j.notify(false)
		check(29*time.Second, 2)
		check(time.Second, 3)
		check(40*time.Second, 3)
		for range 10 {
			j.notify(false)
			check(5*time.Second, 3)
		}
		j.notify(false)
		check(9*time.Second, 3)
		check(time.Second, 4) // Still typing at the one-minute limit.
		check(45*time.Second, 4)
		j.notify(false)
		check(11*time.Second, 4)
		j.notify(false)
		check(11*time.Second, 4)
		check(time.Second, 5)
		// Sync now clears an outstanding edit and resets the poll.
		check(290*time.Second, 5)
		j.notify(false)
		check(time.Second, 5)
		j.notify(true)
		check(0, 6)
		check(299*time.Second, 6)
		check(time.Second, 7)
	})
}

func TestSyncRetryAndInFlightEdits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		j := newJob()
		defer close(j.stop)
		var count atomic.Int32
		go j.loop(gitSchedule, func() (bool, error) {
			calls := count.Add(1)
			if calls <= 4 {
				return true, errors.New("offline")
			}
			if calls == 5 {
				j.notify(false)
			} // Save during the first successful transfer.
			return true, nil
		})
		synctest.Wait()
		for i, delay := range []time.Duration{1, 2, 4, 5} {
			j.notify(false)
			time.Sleep(delay*time.Minute - time.Second)
			synctest.Wait()
			if calls := int(count.Load()); calls != i+1 {
				t.Fatalf("retried early, %d calls", calls)
			}
			if i == 3 {
				j.notify(true)
			} else {
				time.Sleep(time.Second)
			}
			synctest.Wait()
			if calls := int(count.Load()); calls != i+2 {
				t.Fatalf("missing retry after %d errors", i+1)
			}
		}
		time.Sleep(30 * time.Second)
		synctest.Wait()
		if calls := count.Load(); calls != 6 {
			t.Fatal("edit during recovery dropped or duplicated", calls)
		}
	})
}

func TestConfigureSchedulesOnlyChangedJobs(t *testing.T) {
	b := testBook(t, Settings{TrashDays: DefaultTrashDays, Branch: "main"})
	s := b.Settings()
	s.TrashDays = 1
	if err := b.Configure(s); err != nil {
		t.Fatal(err)
	}
	if len(b.git.manual)+len(b.drive.manual) != 0 {
		t.Fatal("retention change scheduled network activity")
	}
	s.Drive = "google-drive:fixture"
	if err := b.Configure(s); err != nil {
		t.Fatal(err)
	}
	if len(b.git.manual) != 0 || len(b.drive.manual) != 1 {
		t.Fatal("backup settings scheduled Git")
	}
	<-b.drive.manual
	if err := b.Configure(s); err != nil {
		t.Fatal(err)
	}
	if len(b.git.manual)+len(b.drive.manual) != 0 {
		t.Fatal("unchanged settings restarted sync")
	}
	n := New()
	n.Trashed, n.TrashedAt, n.Updated = true, 1, 1
	if err := b.write(n); err != nil {
		t.Fatal(err)
	}
	if err := b.Configure(s); err != nil {
		t.Fatal(err)
	}
	if len(b.git.manual) != 1 || len(b.drive.manual) != 1 {
		t.Fatal("trash expiry must schedule both destinations")
	}
}
