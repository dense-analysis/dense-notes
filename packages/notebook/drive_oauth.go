//go:build !android

package notebook

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"dense.notes/packages/secret"
)

// Google treats installed desktop apps as public clients. These build-time
// values identify the application. They must never contain a user's grant.
var desktopGoogleClientID, desktopGoogleClientSecret string

const (
	desktopDriveScope  = "https://www.googleapis.com/auth/drive.file"
	desktopDrivePrefix = "google-oauth:"
	grantDomain        = "Dense Notes Google Drive OAuth\x00v1\x00"
	maxTokenResponse   = 64 << 10
)

var (
	errDriveClient  = errors.New("Google sign-in requires a desktop OAuth client for Dense Notes")
	errDriveConnect = errors.New("sign in to Google Drive again in Settings")
)

func googleClientID() string {
	if id := os.Getenv("DENSE_NOTES_GOOGLE_CLIENT_ID"); id != "" {
		return id
	}
	return desktopGoogleClientID
}

func DriveOAuthConfigured() bool {
	prefix, ok := strings.CutSuffix(googleClientID(), ".apps.googleusercontent.com")
	return ok && prefix != "" && !strings.ContainsAny(prefix, " \t\r\n/?#")
}

// Use a fresh challenge and a random loopback port for each interactive
// request. The browser never receives the verifier or either OAuth token.
func (b *Book) ConnectDrive(ctx context.Context, open func(string) error) (string, error) {
	return b.connectDrive(ctx, open, nil)
}

func (b *Book) connectDrive(ctx context.Context, open func(string) error, transport http.RoundTripper) (string, error) {
	if !DriveOAuthConfigured() {
		return "", errDriveClient
	}
	if _, err := b.sessionVault(); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	clientID := googleClientID()
	var challenge string
	verifier, err := secret.Build(base64.RawURLEncoding.EncodedLen(32), func(dst []byte) error {
		var raw [32]byte
		defer clear(raw[:])
		rand.Read(raw[:])
		base64.RawURLEncoding.Encode(dst, raw[:])
		sum := sha256.Sum256(dst)
		challenge = base64.RawURLEncoding.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		return "", err
	}
	defer verifier.Destroy()
	redirect, code, err := driveAuthorization(ctx, b.drive.stop, open, clientID, challenge)
	if err != nil {
		return "", err
	}
	defer code.Destroy()
	form := url.Values{"grant_type": {"authorization_code"}, "redirect_uri": {redirect}}
	grants, err := fetchDriveTokens(ctx, transport, clientID, form, map[string]*secret.SecretString{
		"code": code, "code_verifier": verifier,
	})
	if err != nil {
		return "", err
	}
	defer grants.destroy()
	if grants.Refresh.Len() == 0 {
		return "", errDriveConnect
	}
	id := NewID()
	if err := b.saveDriveGrant(ctx, clientID, id, &grants.Refresh.SecretString, nil); err != nil {
		return "", err
	}
	return desktopDrivePrefix + id, nil
}

func driveAuthorization(ctx context.Context, stop <-chan struct{}, open func(string) error, clientID, challenge string) (string, *secret.SecretString, error) {
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	if open == nil {
		return "", nil, errors.New("browser unavailable for Google sign-in")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, errors.New("cannot open the local Google sign-in callback")
	}
	host := listener.Addr().String()
	redirect := "http://" + host + "/"
	state := rand.Text()
	query := url.Values{
		"client_id": {clientID}, "redirect_uri": {redirect}, "state": {state},
		"response_type": {"code"}, "scope": {desktopDriveScope},
		"access_type": {"offline"}, "prompt": {"consent select_account"},
		"code_challenge_method": {"S256"}, "code_challenge": {challenge},
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	callback := make(chan *secret.SecretString)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || r.Method != "GET" || r.Host != host || r.URL.Path != "/" ||
			len(q["state"]) != 1 || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(state)) != 1 {
			http.Error(w, "Invalid sign-in response.", http.StatusBadRequest)
			return
		}
		var code *secret.SecretString
		if !q.Has("error") && len(q["code"]) == 1 && q.Get("code") != "" {
			code = secret.FromString(q.Get("code"))
		}
		const message = "Return to Dense Notes to finish. You can close this tab."
		w.Header().Set("Content-Length", strconv.Itoa(len(message)))
		io.WriteString(w, message)
		_ = http.NewResponseController(w).Flush()
		select {
		case callback <- code:
		case <-ctx.Done():
			code.Destroy()
		}
	})
	srv := &http.Server{
		Handler: handler, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second,
		MaxHeaderBytes: 16 << 10, ErrorLog: log.New(io.Discard, "", 0),
	}
	defer srv.Close()
	failed := make(chan error, 2)
	go func() {
		if err := srv.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			failed <- errors.New("Google sign-in callback stopped")
		}
	}()
	go func() {
		if err := open("https://accounts.google.com/o/oauth2/v2/auth?" + query.Encode()); err != nil {
			failed <- errors.New("cannot open the browser for Google sign-in")
		}
	}()
	select {
	case code := <-callback:
		if code == nil {
			return "", nil, errors.New("Google sign-in was declined or incomplete")
		}
		return redirect, code, nil
	case err := <-failed:
		return "", nil, err
	case <-stop:
		return "", nil, errClosed
	case <-ctx.Done():
		return "", nil, ctx.Err()
	}
}

type driveTokens struct {
	Access    jsonSecret `json:"access_token"`
	Refresh   jsonSecret `json:"refresh_token"`
	TokenType string     `json:"token_type"`
	Scope     string     `json:"scope"`
}

func (t *driveTokens) destroy() {
	t.Access.Destroy()
	t.Refresh.Destroy()
}

// HTTP transports may read and close the request asynchronously. Destroy
// waits for the current borrow and makes the payload unreadable on close.
type oauthTokenBody struct {
	data   *secret.SecretString
	offset int
}

func (body *oauthTokenBody) Read(p []byte) (int, error) {
	var n int
	err := body.data.WithBytes(func(b []byte) error {
		if body.offset == len(b) {
			return io.EOF
		}
		n = copy(p, b[body.offset:])
		body.offset += n
		return nil
	})
	return n, err
}

func (body *oauthTokenBody) Close() error {
	body.data.Destroy()
	return nil
}

// Keep credentials out of URLs, redirects and error messages. Neither
// browser diagnostics nor Google error bodies are suitable for the UI.
func fetchDriveTokens(ctx context.Context, transport http.RoundTripper, clientID string, form url.Values, credentials map[string]*secret.SecretString) (*driveTokens, error) {
	clientSecret := os.Getenv("DENSE_NOTES_GOOGLE_CLIENT_SECRET")
	if clientSecret == "" && clientID == desktopGoogleClientID {
		clientSecret = desktopGoogleClientSecret
	}
	if clientSecret != "" {
		form.Set("client_secret", clientSecret)
	}
	form.Set("client_id", clientID)
	for key, s := range credentials {
		if err := s.WithString(func(value string) error { form.Set(key, value); return nil }); err != nil {
			return nil, errDriveConnect
		}
	}
	body := &oauthTokenBody{data: secret.FromString(form.Encode())}
	clear(form)
	defer body.Close()
	req, err := http.NewRequestWithContext(ctx, "POST", "https://oauth2.googleapis.com/token", body)
	if err != nil {
		return nil, errDriveConnect
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.ContentLength = int64(body.data.Len())
	client := &http.Client{
		Transport: transport, Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("cannot reach Google sign-in, check your connection")
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == 429 || res.StatusCode >= 500:
		return nil, errors.New("Google sign-in is temporarily unavailable")
	case res.StatusCode != http.StatusOK:
		return nil, errDriveConnect
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxTokenResponse+1))
	defer clear(raw)
	var grants driveTokens
	if err != nil || len(raw) > maxTokenResponse || json.Unmarshal(raw, &grants) != nil ||
		grants.Access.Len() == 0 || !strings.EqualFold(grants.TokenType, "Bearer") ||
		(grants.Scope != "" && !slices.Contains(strings.Fields(grants.Scope), desktopDriveScope)) {
		grants.destroy()
		return nil, errDriveConnect
	}
	return &grants, nil
}

// Each pending connection gets its own opaque ID. A cancelled change in
// Settings can be forgotten without touching the active connection.
func (b *Book) driveGrantPath(id string) string {
	return filepath.Join(b.dir, "drive-"+id+".oauth")
}

func driveGrantAAD(clientID, id string) []byte {
	return []byte(grantDomain + clientID + "\x00" + id)
}

func (b *Book) readDriveGrant(id string) ([]byte, error) {
	if !validID(id) {
		return nil, errDriveConnect
	}
	path := b.driveGrantPath(id)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxTokenResponse+gcmOverhead {
		return nil, errDriveConnect
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) <= gcmOverhead {
		return nil, errDriveConnect
	}
	return data, nil
}

func (b *Book) saveDriveGrant(ctx context.Context, clientID, id string, refresh *secret.SecretString, previous []byte) error {
	if !validID(id) {
		return errDriveConnect
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return errClosed
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if previous != nil {
		// If the account was disconnected while refreshing, a late
		// response must never recreate the deleted credential.
		current, err := b.readDriveGrant(id)
		if err != nil || !bytes.Equal(current, previous) {
			return errDriveConnect
		}
		if refresh.Len() == 0 {
			return nil // No rotation.
		}
	}
	var sealed []byte
	if err := refresh.WithBytes(func(raw []byte) error {
		sealed = b.vault.aead.Seal(nil, nil, raw, driveGrantAAD(clientID, id))
		return nil
	}); err != nil || atomicWrite(b.driveGrantPath(id), sealed) != nil {
		return errors.New("cannot save Google Drive sign-in on this device")
	}
	return nil
}

func (b *Book) oauthDriveToken(ctx context.Context, id string) (*secret.SecretString, error) {
	return b.refreshDrive(ctx, id, nil)
}

func (b *Book) refreshDrive(ctx context.Context, id string, transport http.RoundTripper) (*secret.SecretString, error) {
	if !DriveOAuthConfigured() {
		return nil, errDriveClient
	}
	v, err := b.sessionVault()
	if err != nil {
		return nil, err
	}
	sealed, err := b.readDriveGrant(id)
	if err != nil {
		return nil, err
	}
	clientID := googleClientID()
	refresh, err := secret.Build(len(sealed)-v.aead.Overhead(), func(dst []byte) error {
		_, err := v.aead.Open(dst[:0], nil, sealed, driveGrantAAD(clientID, id))
		return err
	})
	if err != nil {
		return nil, errDriveConnect
	}
	defer refresh.Destroy()
	grants, err := fetchDriveTokens(ctx, transport, clientID, url.Values{"grant_type": {"refresh_token"}}, map[string]*secret.SecretString{"refresh_token": refresh})
	if err != nil {
		return nil, err
	}
	defer grants.Refresh.Destroy()
	if err := b.saveDriveGrant(ctx, clientID, id, &grants.Refresh.SecretString, sealed); err != nil {
		grants.Access.Destroy()
		return nil, err
	}
	return &grants.Access.SecretString, nil
}

// ForgetDrive deletes a pending or superseded grant on this device.
// Revoking the entire Google project would also break other installations.
func (b *Book) ForgetDrive(target string) error {
	id, ok := strings.CutPrefix(target, desktopDrivePrefix)
	if !ok {
		return nil
	}
	if !validID(id) {
		return errDriveConnect
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.settings.Drive == target {
		return nil // Settings applied before a delayed cancellation.
	}
	if err := os.Remove(b.driveGrantPath(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("could not remove the local Google Drive sign-in")
	}
	return nil
}
