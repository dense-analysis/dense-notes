//go:build !android

package notebook

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"dense.notes/packages/secret"
)

const fixtureClientID = "fixture.apps.googleusercontent.com"

func googleRegistration(t *testing.T) {
	t.Helper()
	t.Setenv("DENSE_NOTES_GOOGLE_CLIENT_ID", fixtureClientID)
	t.Setenv("DENSE_NOTES_GOOGLE_CLIENT_SECRET", "test-registration")
}

// Keep every token request local, even if a test supplies a redirect.
type oauthExchange func(url.Values) (*http.Response, error)

func (exchange oauthExchange) RoundTrip(r *http.Request) (*http.Response, error) {
	defer r.Body.Close()
	if r.Method != "POST" || r.URL.String() != "https://oauth2.googleapis.com/token" ||
		r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || r.ContentLength <= 0 {
		return nil, errors.New("unexpected token request")
	}
	if err := r.ParseForm(); err != nil {
		return nil, err
	}
	return exchange(r.PostForm)
}

func oauthResponse(status int, data string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(data))}
}

func TestDriveOAuthConnectAndRefresh(t *testing.T) {
	googleRegistration(t)
	b := testBook(t, Settings{})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	opened := make(chan string, 1)
	exchange := make(chan url.Values, 1)
	done := make(chan struct{})
	var target string
	var connectErr error
	go func() {
		defer close(done)
		target, connectErr = b.connectDrive(ctx, func(raw string) error {
			opened <- raw
			return nil
		}, oauthExchange(func(q url.Values) (*http.Response, error) {
			exchange <- q
			return oauthResponse(200, `{"token_type":"Bearer","scope":"https://www.googleapis.com/auth/drive.file","access_token":"first-token","refresh_token":"first-grant"}`), nil
		}))
	}()
	var raw string
	select {
	case raw = <-opened:
	case <-done:
		t.Fatal("no browser opened", connectErr)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Scheme != "https" || u.Host != "accounts.google.com" || u.Path != "/o/oauth2/v2/auth" ||
		q.Get("client_id") != fixtureClientID || q.Get("scope") != "https://www.googleapis.com/auth/drive.file" ||
		q.Get("response_type") != "code" || q.Get("access_type") != "offline" || q.Get("prompt") != "consent select_account" ||
		q.Get("code_challenge_method") != "S256" || len(q.Get("state")) < 22 ||
		q.Has("code_verifier") || strings.Contains(raw, "test-registration") {
		t.Fatal("unexpected Google sign-in URL")
	}
	redirect, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || redirect.Scheme != "http" || redirect.Hostname() != "127.0.0.1" || redirect.Port() == "" || redirect.Path != "/" {
		t.Fatal("expected an ephemeral loopback callback")
	}
	client := &http.Client{Timeout: 2 * time.Second}
	for _, tc := range []struct {
		query, host string
		status      int
	}{
		{"state=wrong&code=ignored", "", 400},
		{"state=" + q.Get("state") + "&code=ignored", "other.example", 400},
		{"state=" + q.Get("state") + "&state=wrong&code=ignored", "", 400},
		{"state=" + q.Get("state") + "&code=private%2Bcode", "", 200},
	} {
		req, err := http.NewRequestWithContext(ctx, "GET", redirect.String()+"?"+tc.query, nil)
		if err != nil {
			t.Fatal(err)
		}
		if tc.host != "" {
			req.Host = tc.host
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != tc.status || res.Header.Get("Referrer-Policy") != "no-referrer" ||
			res.Header.Get("Cache-Control") != "no-store" || bytes.Contains(body, []byte("private")) {
			t.Fatalf("bad sign-in response %d, %v", res.StatusCode, err)
		}
	}
	<-done
	id := strings.TrimPrefix(target, "google-oauth:")
	if connectErr != nil || id == target || !validID(id) || b.Settings().Drive != "" {
		t.Fatal("expected a pending Google sign-in, separate from settings", connectErr)
	}
	if res, err := client.Get(redirect.String()); err == nil {
		res.Body.Close()
		t.Fatal("loopback listener remained open")
	}
	form := <-exchange
	hash := sha256.Sum256([]byte(form.Get("code_verifier")))
	if form.Get("grant_type") != "authorization_code" || form.Get("code") != "private+code" ||
		form.Get("client_secret") != "test-registration" || form.Get("client_id") != fixtureClientID ||
		form.Get("redirect_uri") != redirect.String() || len(form.Get("code_verifier")) != 43 ||
		base64.RawURLEncoding.EncodeToString(hash[:]) != q.Get("code_challenge") {
		t.Fatal("bad authorization code exchange or PKCE verification")
	}
	path := b.driveGrantPath(id)
	data, err := os.ReadFile(path)
	if err != nil || len(data) != gcmOverhead+len("first-grant") || bytes.Contains(data, []byte("first-grant")) {
		t.Fatal("refresh grant was not encrypted", err)
	}
	info, err := os.Stat(path)
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatal("unsafe OAuth grant permissions", err)
	}

	b = reopen(t, b)
	for _, current := range []string{"first-grant", "rotated-grant"} {
		token, err := b.refreshDrive(t.Context(), id, oauthExchange(func(q url.Values) (*http.Response, error) {
			if q.Get("refresh_token") != current || q.Get("grant_type") != "refresh_token" || q.Get("client_id") != fixtureClientID || q.Has("code") {
				t.Fatal("incorrect refresh request")
			}
			if current == "first-grant" {
				return oauthResponse(200, `{"access_token":"new-token","token_type":"bearer","refresh_token":"rotated-grant"}`), nil
			}
			return oauthResponse(200, `{"access_token":"new-token","token_type":"Bearer"}`), nil
		}))
		if err != nil {
			t.Fatal(err)
		}
		err = token.WithBytes(func(raw []byte) error {
			if string(raw) != "new-token" {
				t.Error("wrong access token")
			}
			return nil
		})
		token.Destroy()
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := b.ForgetDrive(target); err != nil {
		t.Fatal(err)
	}
	if err := b.ForgetDrive(target); err != nil {
		t.Fatal("forgetting an absent credential should succeed", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("forgotten grant remained on this device")
	}
}

func TestDriveOAuthGrantIsolation(t *testing.T) {
	googleRegistration(t)
	b := testBook(t, Settings{})
	id := NewID()
	refresh := secret.FromString("fixture-grant")
	defer refresh.Destroy()
	if err := b.saveDriveGrant(t.Context(), fixtureClientID, id, refresh, nil); err != nil {
		t.Fatal(err)
	}
	// A delayed settings dismissal must not delete a now-active grant.
	b.mu.Lock()
	b.settings.Drive = "google-oauth:" + id
	b.mu.Unlock()
	if err := b.ForgetDrive("google-oauth:" + id); err != nil {
		t.Fatal(err)
	}
	data, err := b.readDriveGrant(id)
	if err != nil {
		t.Fatal(err)
	}
	other := NewID()
	if err := os.WriteFile(b.driveGrantPath(other), data, 0600); err != nil {
		t.Fatal(err)
	}
	reject := func(id string) {
		t.Helper()
		token, err := b.refreshDrive(t.Context(), id, oauthExchange(func(url.Values) (*http.Response, error) {
			t.Fatal("attempt to send untrusted grant to Google")
			return nil, nil
		}))
		if token != nil || !errors.Is(err, errDriveConnect) {
			t.Fatal("expected a reconnect error", err)
		}
	}
	reject(other)
	reject("../vault")
	if b.ForgetDrive("google-oauth:../vault") == nil {
		t.Fatal("accepted non-UUID path")
	}
	t.Setenv("DENSE_NOTES_GOOGLE_CLIENT_ID", "different.apps.googleusercontent.com")
	reject(id)
	t.Setenv("DENSE_NOTES_GOOGLE_CLIENT_ID", fixtureClientID)
	token, err := b.refreshDrive(t.Context(), id, oauthExchange(func(url.Values) (*http.Response, error) {
		if err := b.Configure(Settings{}); err != nil {
			t.Fatal(err)
		}
		if err := b.ForgetDrive("google-oauth:" + id); err != nil {
			t.Fatal(err)
		}
		return oauthResponse(200, `{"token_type":"Bearer","access_token":"late","refresh_token":"stale"}`), nil
	}))
	if err == nil || token != nil {
		t.Fatal("accepted a token after disconnecting")
	}
	reject(id)
}

func TestDriveOAuthFailures(t *testing.T) {
	googleRegistration(t)
	b := testBook(t, Settings{})
	t.Setenv("DENSE_NOTES_GOOGLE_CLIENT_ID", "invalid")
	if DriveOAuthConfigured() {
		t.Fatal("bad client registration")
	}
	if _, err := b.ConnectDrive(t.Context(), nil); !errors.Is(err, errDriveClient) {
		t.Fatal("expected a configuration error", err)
	}
	t.Setenv("DENSE_NOTES_GOOGLE_CLIENT_ID", fixtureClientID)
	if _, err := b.ConnectDrive(t.Context(), func(string) error { return errors.New("private") }); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("failure to open browser should be redacted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	if _, err := b.ConnectDrive(ctx, func(string) error { cancel(); return nil }); !errors.Is(err, context.Canceled) {
		t.Fatal("expected cancellation", err)
	}
	for _, tc := range []struct {
		status int
		body   string
	}{
		{0, "private"},
		{400, "private"},
		{429, "private"},
		{503, "private"},
		{307, "private"},
		{200, `{"token_type":"Bearer","access_token":"private","scope":"unrequested"}`},
		{200, `{"token_type":"Other","access_token":"private"}`},
		{200, `{"token_type":"Bearer","refresh_token":"private"}`},
		{200, `{"access_token":"private","refresh_token":false}`},
		{200, strings.Repeat("private", maxTokenResponse)},
	} {
		calls := 0
		result, err := fetchDriveTokens(t.Context(), oauthExchange(func(url.Values) (*http.Response, error) {
			calls++
			if tc.status == 0 {
				return nil, errors.New(tc.body)
			}
			res := oauthResponse(tc.status, tc.body)
			if tc.status == 307 {
				res.Header.Set("Location", "https://example.org/private")
			}
			return res, nil
		}), fixtureClientID, url.Values{}, nil)
		if err == nil || result != nil || calls != 1 || strings.Contains(err.Error(), "private") {
			t.Fatalf("unsafe result of HTTP %d response", tc.status)
		}
	}
}
