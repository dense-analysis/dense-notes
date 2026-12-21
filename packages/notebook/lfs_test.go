package notebook

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"dense.notes/packages/secret"
	gitssh "github.com/go-git/go-git/v5/plumbing/transport/ssh"
	"golang.org/x/crypto/ssh"
)

func TestGitHubLFSDiscovery(t *testing.T) {
	for _, remote := range []string{
		"git@github.com:Owner/notes.git",
		"ssh://git@github.com/Owner/notes",
		"ssh://git@ssh.github.com:443/Owner/notes.git",
	} {
		g, ok := githubLFS(Settings{Repository: remote, Branch: "diary"}, identity{}).(*githubImages)
		if !ok || g.repo != "Owner/notes.git" || g.ref != "refs/heads/diary" {
			t.Errorf("did not discover LFS for %s", remote)
		}
	}
	for _, remote := range []string{
		"git@github.com.example:owner/notes.git",
		"https://github.com/owner/notes",
		"ssh://git:password@github.com/owner/notes",
		"ssh://git@github.com:8022/owner/notes.git",
		"git@github.com:owner/..",
		"git@github.com:owner/a/b",
		"git@github.com:owner/notes.git extra",
		"git@github.com:owner/notes;extra",
	} {
		if githubLFS(Settings{Repository: remote}, identity{}) != nil {
			t.Errorf("unexpected LFS discovery for %s", remote)
		}
	}
}

// A real SSH handshake with disposable keys exercises the same host and
// client authentication as the Git connection. Nothing contacts GitHub.
func TestLFSGrant(t *testing.T) {
	key := func() ssh.Signer {
		_, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		signer, err := ssh.NewSignerFromKey(private)
		if err != nil {
			t.Fatal(err)
		}
		return signer
	}
	host, user := key(), key()
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(m ssh.ConnMetadata, pub ssh.PublicKey) (*ssh.Permissions, error) {
		if m.User() != "git" || !bytes.Equal(pub.Marshal(), user.PublicKey().Marshal()) {
			return nil, errors.New("unexpected test key")
		}
		return nil, nil
	}}
	cfg.AddHostKey(host)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	id := identity{&gitssh.PublicKeys{User: "git", Signer: user}}
	id.key.HostKeyCallback = ssh.FixedHostKey(host.PublicKey())
	g := githubLFS(Settings{Repository: "git@github.com:team/notes.git"}, id).(*githubImages)
	defer releaseLFS(g)
	g.host = listener.Addr().String()
	commands := make(chan string, 2)
	go func() {
		for _, href := range []string{testLFSEndpoint, "https://github.com/other/notes.git/info/lfs"} {
			socket, err := listener.Accept()
			if err != nil {
				return
			}
			defer socket.Close()
			_ = socket.SetDeadline(time.Now().Add(10 * time.Second))
			conn, channels, requests, err := ssh.NewServerConn(socket, cfg)
			if err != nil {
				return
			}
			defer conn.Close()
			go ssh.DiscardRequests(requests)
			session, ok := <-channels
			if !ok {
				return
			}
			channel, reqs, err := session.Accept()
			if err != nil {
				return
			}
			req := <-reqs
			var cmd struct{ Command string }
			if req == nil || req.Type != "exec" || ssh.Unmarshal(req.Payload, &cmd) != nil {
				return
			}
			commands <- cmd.Command
			req.Reply(true, nil)
			fmt.Fprintf(channel, `{"href":%q,"header":{"Authorization":"RemoteAuth temporary"}}`, href)
			channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{}))
			channel.Close()
		}
	}()
	for range 2 { // Reuse the SSH grant for subsequent uploads in the same pass.
		a, err := g.grant(t.Context(), "upload")
		if err != nil || !hasLFSValue(a.Href, testLFSEndpoint+"/objects/batch") || !hasLFSValue(a.Header["Authorization"], "RemoteAuth temporary") {
			t.Fatal("failed to discover upload endpoint", err)
		}
	}
	if _, err := g.grant(t.Context(), "download"); !errors.Is(err, errLFS) {
		t.Fatal("accepted an SSH grant for another repository", err)
	}
	for _, op := range []string{"upload", "download"} {
		select {
		case cmd := <-commands:
			if cmd != "git-lfs-authenticate team/notes.git "+op {
				t.Fatal("unexpected SSH command", cmd)
			}
		default:
			t.Fatal("missing SSH command")
		}
	}
}

const testLFSEndpoint = "https://github.com/team/notes.git/info/lfs"

func hasLFSValue(value jsonSecret, expected string) bool {
	var ok bool
	err := value.WithBytes(func(raw []byte) error {
		ok = bytes.Equal(raw, []byte(expected))
		return nil
	})
	return err == nil && ok
}

func lfsValue(s string) jsonSecret { return jsonSecret{*secret.FromString(s)} }

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func lfsClient(t *testing.T, transport roundTripFunc) *githubImages {
	g := githubLFS(Settings{Repository: "git@github.com:team/notes.git", Branch: "main"}, identity{}).(*githubImages)
	for _, op := range []string{"upload", "download"} {
		g.grants[op] = lfsAction{
			Href:   lfsValue(testLFSEndpoint + "/objects/batch"),
			Header: map[string]jsonSecret{"Authorization": lfsValue("RemoteAuth " + op)},
		}
	}
	t.Cleanup(func() { releaseLFS(g) })
	g.client.Transport = transport
	return g
}

func fixtureResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestLFSBatchTransfers(t *testing.T) {
	data := []byte("synthetic ciphertext")
	oid := fmt.Sprintf("%x", sha256.Sum256(data))
	obj := lfsObject{OID: oid, Size: int64(len(data))}
	const signed = "https://github-cloud.s3.amazonaws.com/test?signature=private"
	const verify = testLFSEndpoint + "/verify"
	var steps []string
	g := lfsClient(t, func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		auth := req.Header.Get("Authorization")
		if req.Method == http.MethodPost && (req.Header.Get("Accept") != lfsJSON || req.Header.Get("Content-Type") != lfsJSON) {
			t.Fatal("missing LFS JSON headers")
		}
		switch req.URL.String() {
		case testLFSEndpoint + "/objects/batch":
			var batch struct {
				Operation string
				Ref       struct{ Name string }
				Transfers []string
				Objects   []lfsObject
			}
			if json.NewDecoder(req.Body).Decode(&batch) != nil || req.Method != http.MethodPost ||
				!slices.Equal(batch.Objects, []lfsObject{obj}) || batch.Ref.Name != "refs/heads/main" ||
				!slices.Equal(batch.Transfers, []string{"basic"}) || auth != "RemoteAuth "+batch.Operation {
				t.Fatal("wrong batch request")
			}
			steps = append(steps, batch.Operation)
			actions := ""
			if batch.Operation == "download" {
				actions = fmt.Sprintf(`,"actions":{"download":{"href":%q}}`, signed)
			} else if len(steps) == 1 {
				actions = fmt.Sprintf(`,"actions":{"upload":{"href":%q,"header":{"X-Upload":"ok"}},"verify":{"href":%q,"header":{"Authorization":"verify only"}}}`, signed, verify)
			}
			return fixtureResponse(200, fmt.Sprintf(`{"transfer":"basic","objects":[{"oid":%q,"size":%d%s}]}`, oid, len(data), actions)), nil
		case signed:
			if auth != "" {
				t.Fatal("batch authorization forwarded to object storage")
			}
			steps = append(steps, req.Method)
			if req.Method == http.MethodGet {
				return fixtureResponse(200, string(data)), nil
			}
			body, err := io.ReadAll(req.Body)
			if err != nil || req.Method != http.MethodPut || req.Header.Get("Content-Type") != "application/octet-stream" ||
				req.Header.Get("X-Upload") != "ok" || req.ContentLength != int64(len(data)) || !bytes.Equal(body, data) {
				t.Fatal("wrong upload")
			}
		case verify:
			var verified lfsObject
			if req.Method != http.MethodPost || auth != "verify only" || json.NewDecoder(req.Body).Decode(&verified) != nil || verified != obj {
				t.Fatal("wrong verification")
			}
			steps = append(steps, "verify")
		default:
			t.Fatal("unexpected transfer")
		}
		return fixtureResponse(200, ""), nil
	})
	for range 2 { // No actions on a duplicate upload means the object is already available.
		if err := g.upload(t.Context(), data); err != nil {
			t.Fatal(err)
		}
	}
	got, err := g.download(t.Context(), oid, obj.Size)
	if err != nil || !bytes.Equal(got, data) ||
		!slices.Equal(steps, []string{"upload", "PUT", "verify", "upload", "download", "GET"}) {
		t.Fatalf("transfer mismatch %v, %v", steps, err)
	}
}

func TestLFSRejectsUnsafeTransfers(t *testing.T) {
	g := lfsClient(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("attempted an invalid request")
		return nil, errLFS
	})
	for _, href := range []string{
		"http://github.com/insecure", "https://github.com.example.org/file",
		"https://user:password@github.com/", "https://localhost/", "https://github.com:3000/file",
	} {
		a := lfsAction{Href: lfsValue(href)}
		_, err := g.request(t.Context(), a, http.MethodGet, nil, 8)
		a.destroy()
		if !errors.Is(err, errLFS) {
			t.Fatal("expected refused destination", err)
		}
	}
	if _, err := g.download(t.Context(), "abc", maxSealedImage+1); !errors.Is(err, errLFS) {
		t.Fatal("accepted oversized download", err)
	}
	var calls int
	g.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		resp := fixtureResponse(307, "private")
		resp.Header.Set("Location", "https://github.com/other?private")
		return resp, nil
	})
	if err := g.upload(t.Context(), []byte("upload")); !errors.Is(err, errLFS) || strings.Contains(err.Error(), "private") || calls != 1 {
		t.Fatal("redirect followed or private response exposed", err)
	}
	for _, body := range []string{
		"private", `{"objects":[{"oid":"abc","size":9}]}`,
		`{"objects":[{"oid":"abc","size":8,"error":{"message":"private"}}]}`,
		`{"transfer":"unknown","objects":[{"oid":"abc","size":8}]}`,
		strings.Repeat("a", (128<<10)+1),
	} {
		g.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
			return fixtureResponse(200, body), nil
		})
		if _, err := g.batch(t.Context(), "download", lfsObject{OID: "abc", Size: 8}); !errors.Is(err, errLFS) || strings.Contains(err.Error(), "private") {
			t.Fatal("invalid batch result accepted or exposed", err)
		}
	}
}

func TestLFSActionSecrets(t *testing.T) {
	// JSON escapes and signatures must survive the input and HTTP boundaries.
	const batch = `{"objects":[{"oid":"abc","size":8,"actions":{"download":{"href":"https://github.com/file?x=1\u0026signature=url-private","header":{"Authorization":"Bearer\u0020token-private"}}}}]}`
	g := lfsClient(t, func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		if req.Method == http.MethodPost {
			return fixtureResponse(200, batch), nil
		}
		if req.Header.Get("Authorization") != "Bearer token-private" || req.URL.Query().Get("signature") != "url-private" {
			t.Fatal("action credentials did not reach the correct destination")
		}
		return nil, fmt.Errorf("rejected %s", req.Header.Get("Authorization"))
	})
	actions, err := g.batch(t.Context(), "download", lfsObject{OID: "abc", Size: 8})
	if err != nil {
		t.Fatal(err)
	}
	defer actions.destroy()
	encoded, err := json.Marshal(actions)
	if err != nil || bytes.Contains(encoded, []byte("private")) || strings.Contains(fmt.Sprintf("%v %+v %#v", actions, actions, actions), "private") {
		t.Fatal("exposed a signed URL or authorization header")
	}
	a := actions["download"]
	_, err = g.request(t.Context(), a, http.MethodGet, nil, 8)
	if !errors.Is(err, errLFS) || strings.Contains(err.Error(), "private") {
		t.Fatal("exposed transport details")
	}
	actions.destroy()
	token := a.Header["Authorization"]
	if a.Href.Len() != 0 || token.Len() != 0 {
		t.Fatal("retained action credentials")
	}
	var bad lfsAction
	if json.Unmarshal([]byte(`{"href":"url-private","header":{"Authorization":42}}`), &bad) == nil || bad.Href.Len() != 0 {
		t.Fatal("retained a partially decoded action")
	}
}

func TestLFSReleasesGrantsAfterSync(t *testing.T) {
	s, _ := sshRepository(t)
	b := testBook(t, s)
	save(t, b, New())
	key, err := auth(b.dir, s)
	if err != nil {
		t.Fatal(err)
	}
	for _, canceled := range []bool{false, true} {
		g := lfsClient(t, func(*http.Request) (*http.Response, error) {
			t.Fatal("unexpected network transfer")
			return nil, errLFS
		})
		upload, download := g.grants["upload"], g.grants["download"]
		ctx, cancel := context.WithCancel(t.Context())
		if canceled {
			cancel()
		}
		err := b.syncRepository(ctx, s, key, g)
		cancel()
		if (err != nil) != canceled {
			t.Fatalf("sync canceled=%v: %v", canceled, err)
		}
		for _, action := range []lfsAction{upload, download} {
			token := action.Header["Authorization"]
			if len(g.grants) != 0 || token.Len() != 0 || action.Href.Len() != 0 {
				t.Fatal("credentials outlived sync")
			}
		}
	}
}
