package notebook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dense.notes/packages/secret"
)

// DriveAccount labels a user-selectable system account or mounted Drive.
// Only Target goes into local settings. Credentials belong to the OS.
type DriveAccount struct {
	Label, Target string
}

const googleDriveBase = "https://www.googleapis.com"

// UploadDriveBackup borrows an Android system account token for one
// encrypted snapshot. The caller owns the token and the temporary file.
func UploadDriveBackup(archive string, token *secret.SecretString) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return uploadGoogle(ctx, archive, token, &http.Client{}, googleDriveBase, time.Now())
}

// Keep backups from different notebooks or devices separate, even if they
// share a Google account. This identifier stays outside the notebook archive.
func backupID(dir string) (string, error) {
	path := filepath.Join(dir, "backup-id")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		id := NewID()
		return id, atomicWrite(path, []byte(id))
	}
	if err != nil {
		return "", err
	}
	if !validID(string(data)) {
		return "", errors.New("invalid local backup ID")
	}
	return string(data), nil
}

// The caller owns and destroys any token returned by the OS.
type accountToken func(context.Context, string) (*secret.SecretString, error)

func backupToDrive(ctx context.Context, target, archive string, getToken accountToken, client *http.Client, base string, now time.Time) error {
	kind, value, ok := strings.Cut(target, ":")
	if !ok || !validDrive(target) {
		return errors.New("choose Google Drive in Settings")
	}
	if kind == "folder" {
		id, err := backupID(filepath.Dir(archive))
		if err != nil {
			return err
		}
		return copyToDriveFolder(value, id, now.Format("2006-01-02")+".zip", archive)
	}
	if kind != "google-drive" && kind != "google-oauth" {
		return errors.New("choose a desktop Drive destination")
	}
	token, err := getToken(ctx, value)
	defer token.Destroy()
	if err != nil {
		return err
	}
	return uploadGoogle(ctx, archive, token, client, base, now)
}

func uploadGoogle(ctx context.Context, archive string, token *secret.SecretString, client *http.Client, base string, now time.Time) error {
	if token.Len() == 0 {
		return errors.New("sign in to Google again")
	}
	id, err := backupID(filepath.Dir(archive))
	if err != nil {
		return err
	}
	name := now.Format("2006-01-02") + ".zip"
	// Never forward credentials to an HTTP redirect.
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	d := driveAPI{client: &c, base: base, token: token, device: id}
	return d.upload(ctx, name, archive)
}

// Never recreate a missing mount point or replace yesterday's snapshot.
func copyToDriveFolder(folder, id, name, archive string) error {
	if st, err := os.Stat(folder); err != nil || !st.IsDir() {
		return errors.New("Drive folder unavailable. Reconnect Google Drive or choose another folder")
	}
	dest := filepath.Join(folder, "Dense Notes "+id[:8])
	if err := os.Mkdir(dest, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	st, err := os.Lstat(dest)
	if err != nil || !st.IsDir() {
		return errors.New("invalid backup folder")
	}
	in, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(dest, ".upload-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	if _, err = io.Copy(out, in); err == nil {
		err = out.Sync()
	}
	if closer := out.Close(); err == nil {
		err = closer
	}
	if err != nil {
		return err
	}
	return os.Rename(out.Name(), filepath.Join(dest, name))
}

// Drive only receives ZIPs. Metadata lookups select this device's folder
// and daily file, without reading any remote note contents.
type driveAPI struct {
	client       *http.Client
	base, device string
	token        *secret.SecretString
}

func (d *driveAPI) request(ctx context.Context, method, endpoint string, body io.Reader, size int64, result any) error {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return errors.New("invalid Google Drive destination")
	}
	return d.send(req, size, result)
}

func (d *driveAPI) send(req *http.Request, size int64, result any) error {
	// net/http requires an immutable header value. Keep it on this request only.
	if err := d.token.WithBytes(func(token []byte) error {
		req.Header.Set("Authorization", "Bearer "+string(token))
		return nil
	}); err != nil {
		return errors.New("sign in to Google again")
	}
	if req.Method == http.MethodPut {
		req.Header.Set("Content-Type", "application/zip")
		req.ContentLength = size
	} else if req.Body != nil {
		req.Header.Set("Content-Type", "application/json; charset=UTF-8")
		if size > 0 {
			req.Header.Set("X-Upload-Content-Type", "application/zip")
			req.Header.Set("X-Upload-Content-Length", fmt.Sprint(size))
		}
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return errors.New("could not reach Google Drive. Check the connection and try again")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return errors.New("Google Drive authorization expired")
	}
	if resp.StatusCode == http.StatusForbidden {
		return errors.New("Google Drive denied access. Check storage and reconnect the account")
	}
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("Google Drive returned %s", http.StatusText(resp.StatusCode))
	}
	if session, ok := result.(**secret.SecretString); ok {
		// The resumable upload URL is itself a credential.
		*session = secret.FromString(resp.Header.Get("Location"))
	} else if result != nil {
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(result); err != nil {
			return errors.New("invalid response from Google Drive")
		}
	}
	return nil
}

const driveFolderType = "application/vnd.google-apps.folder"

type fileID struct {
	ID string `json:"id"`
}

func (d *driveAPI) find(ctx context.Context, parent, name, kind string) (string, error) {
	// All values are generated by the app or validated Drive file IDs.
	q := fmt.Sprintf("trashed = false and '%s' in parents and name = '%s' and mimeType = '%s' and appProperties has { key='denseNotes' and value='%s' }", parent, name, kind, d.device)
	values := url.Values{"q": {q}, "spaces": {"drive"}, "fields": {"files(id)"}, "pageSize": {"1"}}
	var listing struct {
		Files []fileID `json:"files"`
	}
	err := d.request(ctx, "GET", d.base+"/drive/v3/files?"+values.Encode(), nil, 0, &listing)
	if err != nil || len(listing.Files) == 0 {
		return "", err
	}
	if !isDriveID(listing.Files[0].ID) {
		return "", errors.New("invalid Google Drive item")
	}
	return listing.Files[0].ID, nil
}

func isDriveID(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r != '-' && r != '_' && !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func (d *driveAPI) metadata(parent, name, kind string) io.Reader {
	b, _ := json.Marshal(map[string]any{"name": name, "parents": []string{parent}, "mimeType": kind, "appProperties": map[string]string{"denseNotes": d.device}})
	return bytes.NewReader(b)
}

func (d *driveAPI) upload(ctx context.Context, name, archive string) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return err
	}
	folderName := "Dense Notes " + d.device[:8]
	parent, err := d.find(ctx, "root", folderName, driveFolderType)
	if err != nil {
		return err
	}
	if parent == "" {
		var folder fileID
		err = d.request(ctx, "POST", d.base+"/drive/v3/files?fields=id", d.metadata("root", folderName, driveFolderType), 0, &folder)
		if err != nil {
			return err
		}
		if !isDriveID(folder.ID) {
			return errors.New("Google Drive did not create a folder")
		}
		parent = folder.ID
	}
	id, err := d.find(ctx, parent, name, "application/zip")
	if err != nil {
		return err
	}
	endpoint := d.base + "/upload/drive/v3/files"
	method, body := "POST", d.metadata(parent, name, "application/zip")
	if id != "" {
		method = "PATCH"
		endpoint += "/" + id
		body = strings.NewReader("{}")
	}
	var session *secret.SecretString
	if err := d.request(ctx, method, endpoint+"?uploadType=resumable", body, stat.Size(), &session); err != nil {
		return err
	}
	var req *http.Request
	err = session.WithString(func(location string) error {
		var err error
		req, err = http.NewRequestWithContext(ctx, "PUT", location, file)
		return err
	})
	session.Destroy()
	host, parseErr := url.Parse(d.base)
	if err != nil || parseErr != nil || req.URL.Scheme != host.Scheme || req.URL.Host != host.Host ||
		req.URL.User != nil || !strings.HasPrefix(req.URL.Path, "/upload/") {
		return errors.New("unexpected Google Drive upload destination")
	}
	return d.send(req, stat.Size(), nil)
}
