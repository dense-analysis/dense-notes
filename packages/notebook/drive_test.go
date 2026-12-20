//go:build !android

package notebook

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type driveFixture struct {
	t        *testing.T
	mu       sync.Mutex
	folder   string
	archive  []byte
	writes   int
	deny     bool
	expected string
}

func (f *driveFixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer fixture-only" {
		f.t.Error("expected only fixture credentials")
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	const name = "2026-06-13.zip"
	metadata := func(parent, kind string) string {
		var obj struct {
			Name, MimeType string
			Parents        []string
			AppProperties  map[string]string
		}
		if err := json.NewDecoder(r.Body).Decode(&obj); err != nil {
			f.t.Error(err)
			return ""
		}
		id := obj.AppProperties["denseNotes"]
		if !validID(id) || obj.MimeType != kind || len(obj.Parents) != 1 || obj.Parents[0] != parent {
			f.t.Errorf("incorrect Drive metadata %v", obj)
		}
		if kind == driveFolderType {
			if !strings.HasPrefix(obj.Name, "Dense Notes ") {
				f.t.Error("wrong backup folder")
			}
		} else if id != f.folder || obj.Name != name {
			f.t.Error("wrong date or device")
		}
		return id
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /drive/v3/files":
		q := r.URL.Query().Get("q")
		if !strings.Contains(q, "trashed = false") || !strings.Contains(q, "appProperties") || !strings.Contains(q, f.folder) {
			f.t.Errorf("missing device filter %s", q)
		}
		switch {
		case strings.Contains(q, "'root' in parents") && strings.Contains(q, driveFolderType):
			if f.folder != "" {
				io.WriteString(w, `{"files":[{"id":"folder"}]}`)
				return
			}
		case strings.Contains(q, "'folder' in parents") && strings.Contains(q, name):
			if f.writes > 0 {
				io.WriteString(w, `{"files":[{"id":"backup"}]}`)
				return
			}
		default:
			f.t.Errorf("wrong query %s", q)
		}
		io.WriteString(w, `{"files":[]}`)
	case "POST /drive/v3/files":
		if f.folder != "" {
			f.t.Error("duplicate backup folder")
		}
		f.folder = metadata("root", driveFolderType)
		io.WriteString(w, `{"id":"folder"}`)
	case "POST /upload/drive/v3/files", "PATCH /upload/drive/v3/files/backup":
		if (r.Method == "POST") != (f.writes == 0) || r.URL.Query().Get("uploadType") != "resumable" || r.Header.Get("X-Upload-Content-Type") != "application/zip" {
			f.t.Error("expected resumable create then update")
		}
		if r.Method == "POST" {
			metadata("folder", "application/zip")
		}
		f.expected = r.Header.Get("X-Upload-Content-Length")
		w.Header().Set("Location", "https://"+r.Host+"/upload/session")
	case "PUT /upload/session":
		if f.deny {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		data, err := io.ReadAll(r.Body)
		if err != nil || fmt.Sprint(len(data)) != f.expected || r.Header.Get("Content-Type") != "application/zip" {
			f.t.Error("incorrect ZIP upload")
		}
		f.archive = data
		f.writes++
		io.WriteString(w, `{"id":"backup"}`)
	default:
		f.t.Errorf("unexpected Drive request %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *driveFixture) verify(n Note, writes int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.writes != writes || f.folder == "" {
		f.t.Fatalf("got %d uploads, metadata %v", f.writes, f.folder)
	}
	verifySnapshot(f.t, f.archive, n)
}

func verifySnapshot(t *testing.T, data []byte, n Note) {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if len(z.File) != 2 {
		t.Fatal("unexpected archive contents")
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "notes"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{vaultFile, n.ID + ".md"} {
		payload, err := fs.ReadFile(z, "notes/"+name)
		if err != nil || bytes.Contains(payload, []byte(n.Text)) || bytes.Contains(payload, []byte(testPassword)) {
			t.Fatal("missing or unprotected backup entry", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, "notes", name), payload, 0600); err != nil {
			t.Fatal(err)
		}
	}
	restored, err := openTest(dir, testPassword, false)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if !same(restored.notes[n.ID], n) {
		t.Error("unexpected note after restoring the ZIP")
	}
}

func TestDriveUpload(t *testing.T) {
	api := &driveFixture{t: t}
	server := httptest.NewTLSServer(api)
	defer server.Close()
	token := func(ctx context.Context, id string) (string, error) {
		if id != "fixture" {
			t.Fatalf("unexpected account %s", id)
		}
		return "fixture-only", nil
	}
	upload := func(target, archive string) error {
		return backupToDrive(t.Context(), target, archive, token, server.Client(), server.URL, time.Date(2026, 6, 13, 0, 0, 0, 0, time.UTC))
	}
	s, remote := sshRepository(t)
	s.Drive = "google-drive:fixture"
	b := testBook(t, s)
	n := New("test")
	for i, body := range []string{"first", "second with **new** content"} {
		n.Text = body
		n = save(t, b, n)
		if err := b.backup(s, upload); err != nil {
			t.Fatal(err)
		}
		api.verify(n, i+1)
	}
	api.mu.Lock()
	api.deny = true
	api.mu.Unlock()
	previous := n
	n.Text = "Keep working offline"
	n = save(t, b, n)
	if err := b.backup(s, upload); err == nil || !strings.Contains(err.Error(), "denied access") {
		t.Fatalf("expected Drive rejection, got %v", err)
	}
	api.verify(previous, 2)
	n.Text += " despite Drive failure."
	n = save(t, b, n)
	reopened, err := openTest(b.dir, testPassword, false)
	if err != nil || reopened.snapshot()[n.ID].Text != n.Text {
		t.Fatalf("local edits lost: %v", err)
	}
	t.Cleanup(reopened.Close)
	syncNow(t, reopened)
	if !same(readGitNote(t, remote, "main", n.ID), n) {
		t.Fatal("Git sync did not preserve edits after Drive failure")
	}
	if err := uploadDrive("other", ""); err == nil {
		t.Fatal("accepted a non-Drive remote")
	}
}

func TestDriveFolder(t *testing.T) {
	source, folder := t.TempDir(), t.TempDir()
	archive := filepath.Join(source, "snapshot.zip")
	target := "folder:" + folder
	copyFile := func(date, contents string) {
		t.Helper()
		if err := os.WriteFile(archive, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		when, err := time.Parse(time.DateOnly, date)
		if err != nil {
			t.Fatal(err)
		}
		if err := backupToDrive(t.Context(), target, archive, nil, nil, "", when); err != nil {
			t.Fatal(err)
		}
	}
	copyFile("2026-01-01", "yesterday")
	copyFile("2026-01-02", "today")
	copyFile("2026-01-02", "today again")
	id, err := backupID(source)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"2026-01-01": "yesterday", "2026-01-02": "today again"} {
		data, err := os.ReadFile(filepath.Join(folder, "Dense Notes "+id[:8], name+".zip"))
		if err != nil || string(data) != want {
			t.Fatal("missing snapshot", err)
		}
	}
	missing := filepath.Join(folder, "missing")
	if err := uploadDrive("folder:"+missing, archive); err == nil {
		t.Fatal("missing mount accepted")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("recreated missing mount")
	}
}

func TestUntrustedUploadLocation(t *testing.T) {
	api := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			io.WriteString(w, `{"files":[{"id":"existing"}]}`)
			return
		}
		if r.Method != "PATCH" {
			t.Error("followed unsafe session URL")
		}
		w.Header().Set("Location", "https://other.invalid/upload/session")
	}))
	defer api.Close()
	src := filepath.Join(t.TempDir(), "note.zip")
	if err := os.WriteFile(src, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	err := backupToDrive(t.Context(), "google-drive:fixture", src, func(context.Context, string) (string, error) { return "fixture", nil }, api.Client(), api.URL, time.Now())
	if err == nil || !strings.Contains(err.Error(), "unexpected Google Drive upload destination") {
		t.Fatal(err)
	}
}

// A locally mounted Drive folder must receive automatic backups without
// configuring a repository or pressing Sync.
func TestAutomaticFolderBackupWithoutGit(t *testing.T) {
	home, folder := t.TempDir(), t.TempDir()
	t.Setenv("DENSE_NOTES_HOME", home)
	b, err := openTestDesktop(testPassword, true)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	note := b.List("All notes", "")[0]
	note.Text = "Offline content"
	note = save(t, b, note)
	s := b.Settings()
	s.Drive = "folder:" + folder
	if err := b.Configure(s); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		files, err := filepath.Glob(filepath.Join(folder, "Dense Notes *", "*.zip"))
		if err != nil {
			t.Fatal(err)
		}
		if len(files) == 1 {
			data, err := os.ReadFile(files[0])
			if err != nil {
				t.Fatal(err)
			}
			verifySnapshot(t, data, note)
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no automatic backup, status %#v", b.Status())
		}
		time.Sleep(25 * time.Millisecond)
	}
}
