//go:build !android && !windows

package notebook

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/md5"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// The drive backend in rclone has no custom API URL. Terminate CONNECT here
// and serve the fixture directly on the same socket. No traffic is forwarded.
func runLocalDrive(t *testing.T, api http.Handler) {
	t.Helper()
	rclone, err := exec.LookPath("rclone")
	if err != nil {
		t.Skip("rclone is not installed")
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), DNSNames: []string{"www.googleapis.com", "drive.googleapis.com"},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	tlsConfig := &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" || (r.Host != "www.googleapis.com:443" && r.Host != "drive.googleapis.com:443") {
			t.Errorf("unexpected request: %s %s", r.Method, r.Host)
			w.WriteHeader(http.StatusForbidden)
			return
		}
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(10 * time.Second))
		fmt.Fprint(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
		secure := tls.Server(conn, tlsConfig)
		defer secure.Close()
		req, err := http.ReadRequest(bufio.NewReader(secure))
		if err != nil {
			t.Error(err)
			return
		}
		defer req.Body.Close()
		resp := httptest.NewRecorder()
		resp.Header().Set("Connection", "close")
		resp.Header().Set("Content-Type", "application/json")
		api.ServeHTTP(resp, req)
		if err := resp.Result().Write(secure); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(proxy.Close)
	dir := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write("fixture.pem", string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})))
	write("fixture.conf", `[fixture]
type = drive
root_folder_id = root
token = {"access_token":"fixture-only","token_type":"Bearer","expiry":"2099-01-01T00:00:00Z"}

[other]
type = local
`)
	// A clean environment keeps the user's rclone config, credentials, proxies
	// and trust settings out of the test. Only this subprocess trusts our cert.
	write("rclone", `#!/bin/sh
exec /usr/bin/env -i HOME="$FIXTURE_HOME" RCLONE_CONFIG="$FIXTURE_HOME/fixture.conf" \
    HTTP_PROXY="$FIXTURE_URL" HTTPS_PROXY="$FIXTURE_URL" RCLONE_CA_CERT="$FIXTURE_HOME/fixture.pem" \
    "$FIXTURE_RCLONE" "$@" 2>> "$FIXTURE_HOME/log"
`)
	t.Setenv("FIXTURE_HOME", dir)
	t.Setenv("FIXTURE_RCLONE", rclone)
	t.Setenv("FIXTURE_URL", proxy.URL)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Cleanup(func() {
		if t.Failed() {
			log, _ := os.ReadFile(filepath.Join(dir, "log"))
			t.Logf("rclone log: %s", log)
		}
	})
}

type driveFixture struct {
	t       *testing.T
	mu      sync.Mutex
	file    map[string]any
	archive []byte
	writes  int
	deny    bool
}

func (f *driveFixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.t.Logf("%s %s %s", r.Method, r.URL.Path, r.URL.Query().Get("q"))
	if r.Header.Get("Authorization") != "Bearer fixture-only" {
		f.t.Error("expected only fixture credentials")
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /drive/v3/about":
		io.WriteString(w, `{"exportFormats":{},"importFormats":{}}`)
	case "GET /drive/v3/files":
		files := []map[string]any{}
		if strings.Contains(r.URL.Query().Get("q"), "Dense Notes") {
			files = append(files, map[string]any{"id": "folder", "name": "Dense Notes", "mimeType": "application/vnd.google-apps.folder"})
		} else if f.file != nil {
			files = append(files, f.file)
		}
		json.NewEncoder(w).Encode(map[string]any{"files": files})
	case "POST /upload/drive/v3/files", "PATCH /upload/drive/v3/files/backup":
		if (r.Method == "POST") != (f.file == nil) {
			f.t.Errorf("expected exactly one create followed by updates, got %s", r.Method)
		}
		if f.deny {
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, `{"error":{"code":403,"message":"write denied"}}`)
			return
		}
		_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || params["boundary"] == "" {
			f.t.Errorf("expected a multipart upload, got %v", r.Header)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		parts := multipart.NewReader(r.Body, params["boundary"])
		meta, err := parts.NextPart()
		if err != nil || json.NewDecoder(meta).Decode(&f.file) != nil {
			f.t.Error("missing file metadata")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		file, err := parts.NextPart()
		if err != nil {
			f.t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.archive, err = io.ReadAll(file)
		if err != nil {
			f.t.Error(err)
		}
		f.file["id"] = "backup"
		f.file["size"] = fmt.Sprint(len(f.archive))
		f.file["md5Checksum"] = fmt.Sprintf("%x", md5.Sum(f.archive))
		f.writes++
		json.NewEncoder(w).Encode(f.file)
	default:
		f.t.Errorf("unexpected Drive request: %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *driveFixture) verify(n Note, writes int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.writes != writes || f.file["name"] != time.Now().Format("2006-01-02")+".zip" || fmt.Sprint(f.file["parents"]) != "[folder]" {
		f.t.Fatalf("got %d uploads, metadata %v", f.writes, f.file)
	}
	z, err := zip.NewReader(bytes.NewReader(f.archive), int64(len(f.archive)))
	if err != nil {
		f.t.Fatal(err)
	}
	if len(z.File) != 1 || z.File[0].Name != "notes/"+n.ID+".md" {
		f.t.Fatal("unexpected archive contents")
	}
	r, err := z.File[0].Open()
	if err != nil {
		f.t.Fatal(err)
	}
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(data, encode(n)) {
		f.t.Errorf("archive note = %q, %v", data, err)
	}
}

func TestDriveUpload(t *testing.T) {
	api := &driveFixture{t: t}
	runLocalDrive(t, api)
	s, remote := sshRepository(t)
	s.Drive = "fixture"
	b := testBook(t, s)
	n := New("test")
	for i, body := range []string{"first", "second with **new** content"} {
		n.Text = body
		n = save(t, b, n)
		if err := b.backup(s, uploadDrive); err != nil {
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
	if err := b.backup(s, uploadDrive); err == nil || !strings.Contains(err.Error(), "rclone upload") {
		t.Fatalf("expected Drive rejection, got %v", err)
	}
	api.verify(previous, 2)
	n.Text += " despite Drive failure."
	n = save(t, b, n)
	reopened, err := Open(b.dir)
	if err != nil || reopened.snapshot()[n.ID].Text != n.Text {
		t.Fatalf("local edits lost: %v", err)
	}
	t.Cleanup(reopened.Close)
	syncNow(t, reopened)
	if gitCommand(t, remote, "show", "main:notes/"+n.ID+".md") != string(encode(n)) {
		t.Fatal("Git sync did not preserve edits after Drive failure")
	}
	if err := uploadDrive("other", ""); err == nil {
		t.Fatal("accepted a non-Drive remote")
	}
}
