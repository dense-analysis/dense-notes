package notebook

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"dense.notes/packages/secret"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"golang.org/x/crypto/ssh"
)

const lfsJSON = "application/vnd.git-lfs+json"

var githubRepo = regexp.MustCompile("^[A-Za-z0-9_-]+/[A-Za-z0-9_.-]+$")
var errLFS = errors.New("GitHub LFS transfer failed")

// Only LFS input can unmarshal these fields. Neither signed URLs nor
// authorization values should be printable, serializable or persisted.
type jsonSecret struct{ secret.SecretString }

func (v *jsonSecret) UnmarshalJSON(raw []byte) error {
	v.Destroy()
	if len(raw) < 2 || raw[0] != '"' {
		return errLFS
	}
	// encoding/json has already validated the string. Most URLs and
	// tokens need no unescaping, so avoid an immutable copy of them.
	if !bytes.ContainsRune(raw, '\\') {
		v.SecretString = *secret.New(raw[1 : len(raw)-1])
		return nil
	}
	var decoded string
	if json.Unmarshal(raw, &decoded) != nil {
		return errLFS
	}
	v.SecretString = *secret.FromString(decoded)
	return nil
}

type lfsAction struct {
	Href   jsonSecret
	Header map[string]jsonSecret
}

// A failed UnmarshalJSON can prevent an action from being inserted in
// the response map. Clean up any fields already decoded in that case.
func (a *lfsAction) UnmarshalJSON(data []byte) error {
	type wire lfsAction
	if err := json.Unmarshal(data, (*wire)(a)); err != nil {
		a.destroy()
		return errLFS
	}
	return nil
}

func (a lfsAction) destroy() {
	a.Href.Destroy()
	for _, value := range a.Header {
		value.Destroy()
	}
}

type lfsActions map[string]lfsAction

func (actions lfsActions) destroy() {
	for _, a := range actions {
		a.destroy()
	}
	clear(actions)
}

type lfsObject struct {
	OID  string `json:"oid"`
	Size int64  `json:"size"`
}
type githubImages struct {
	host, repo, ref string
	key             identity
	client          *http.Client
	// Per sync pass only. Upload and download grants are distinct.
	grants lfsActions
}

func githubLFS(s Settings, key identity) imageLFS {
	ep, err := transport.NewEndpoint(s.Repository)
	if err != nil || ep.Protocol != "ssh" || ep.Password != "" {
		return nil
	}
	host := strings.ToLower(ep.Host)
	port := ep.Port
	if port <= 0 {
		port = 22
	}
	if !(host == "github.com" && port == 22 || host == "ssh.github.com" && port == 443) {
		return nil
	}
	repo := strings.TrimSuffix(strings.TrimPrefix(ep.Path, "/"), ".git")
	if !githubRepo.MatchString(repo) || strings.HasSuffix(repo, "/.") || strings.HasSuffix(repo, "/..") {
		return nil
	}
	return &githubImages{host: net.JoinHostPort(host, strconv.Itoa(port)), repo: repo + ".git", ref: "refs/heads/" + s.Branch, key: key,
		client: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		grants: lfsActions{}}
}

// Drop both cached grants on every exit from the sync pass.
func releaseLFS(lfs imageLFS) {
	if g, ok := lfs.(*githubImages); ok {
		g.grants.destroy()
	}
}

// A fixed-size buffer avoids leaving copies of credentials behind when
// growing response buffers. Callers wipe successful metadata responses.
func readLFSResponse(r io.Reader, limit int64) ([]byte, error) {
	data := make([]byte, limit+1)
	used := 0
	for {
		n, err := r.Read(data[used:])
		used += n
		if used == len(data) || err != nil && err != io.EOF {
			clear(data)
			return nil, errLFS
		}
		if err == io.EOF {
			return data[:used], nil
		}
	}
}

// Use the Git connection's SSH key and host verification. Never read an LFS
// endpoint or credentials from notebook files or the fetched repository.
func (g *githubImages) grant(ctx context.Context, operation string) (lfsAction, error) {
	if a, ok := g.grants[operation]; ok {
		return a, nil
	}
	var a lfsAction
	cfg, err := g.key.ClientConfig()
	if err != nil {
		return a, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", g.host)
	if err != nil {
		return a, errLFS
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	c, channels, requests, err := ssh.NewClientConn(conn, g.host, cfg)
	if err != nil {
		return a, errLFS
	}
	client := ssh.NewClient(c, channels, requests)
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		return a, errLFS
	}
	defer session.Close()
	reader, err := session.StdoutPipe()
	if err != nil || session.Start("git-lfs-authenticate "+g.repo+" "+operation) != nil {
		return a, errLFS
	}
	data, err := readLFSResponse(reader, 64<<10)
	if err != nil {
		return a, errLFS
	}
	defer clear(data)
	if session.Wait() != nil || json.Unmarshal(data, &a) != nil {
		a.destroy()
		return lfsAction{}, errLFS
	}
	if token := a.Header["Authorization"]; token.Len() == 0 {
		a.destroy()
		return lfsAction{}, errLFS
	}
	// Only accept a grant for this repository. Discard the supplied URL
	// and construct the batch endpoint ourselves, including when omitted.
	path := "/" + g.repo + "/info/lfs"
	if a.Href.Len() > 0 {
		err = a.Href.WithString(func(raw string) error {
			u, err := url.Parse(raw)
			if err != nil || u.Scheme != "https" || u.User != nil || u.Host != "github.com" ||
				!strings.EqualFold(strings.TrimSuffix(u.Path, "/"), path) || u.RawQuery != "" || u.Fragment != "" {
				return errLFS
			}
			return nil
		})
		if err != nil {
			a.destroy()
			return lfsAction{}, errLFS
		}
	}
	a.Href.Destroy()
	a.Href = jsonSecret{*secret.FromString("https://github.com" + path + "/objects/batch")}
	g.grants[operation] = a
	return a, nil
}

func (g *githubImages) request(ctx context.Context, action lfsAction, method string, payload []byte, limit int64) ([]byte, error) {
	// net/http requires strings at the request boundary. Validate the
	// actual parsed URL before setting credentials or sending any data.
	var req *http.Request
	if action.Href.Len() == 0 || action.Href.WithString(func(href string) error {
		var err error
		req, err = http.NewRequestWithContext(ctx, method, href, bytes.NewReader(payload))
		return err
	}) != nil {
		return nil, errLFS
	}
	u := req.URL
	if u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return nil, errLFS
	}
	host := strings.ToLower(u.Hostname())
	if host != "github.com" && !strings.HasSuffix(host, ".github.com") && !strings.HasSuffix(host, ".githubusercontent.com") &&
		!(strings.Contains(host, ".s3") && strings.HasSuffix(host, ".amazonaws.com")) && !strings.HasSuffix(host, ".blob.core.windows.net") {
		return nil, errLFS
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", lfsJSON)
		req.Header.Set("Accept", lfsJSON)
	}
	if method == http.MethodPut {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	for k, v := range action.Header {
		if err := v.WithString(func(value string) error {
			req.Header.Set(k, value)
			return nil
		}); err != nil {
			return nil, errLFS
		}
	}
	// Responses and errors can include signed URLs. Keep them out of status,
	// logs and all files. Only action-specific headers follow a signed URL.
	resp, err := g.client.Do(req)
	if err != nil {
		return nil, errLFS
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%w (HTTP %d)", errLFS, resp.StatusCode)
	}
	return readLFSResponse(resp.Body, limit)
}

func (g *githubImages) batch(ctx context.Context, operation string, obj lfsObject) (lfsActions, error) {
	grant, err := g.grant(ctx, operation)
	if err != nil {
		return nil, err
	}
	payload, _ := json.Marshal(map[string]any{"operation": operation, "transfers": []string{"basic"}, "ref": map[string]string{"name": g.ref}, "objects": []lfsObject{obj}})
	data, err := g.request(ctx, grant, http.MethodPost, payload, 128<<10)
	if err != nil {
		return nil, err
	}
	defer clear(data)
	var result struct {
		Transfer string
		Objects  []struct {
			lfsObject
			Actions lfsActions
			Error   *struct{}
		}
	}
	// A decoder error can leave partially populated objects.
	defer func() {
		for _, r := range result.Objects {
			r.Actions.destroy()
		}
	}()
	if json.Unmarshal(data, &result) != nil || len(result.Objects) != 1 || result.Transfer != "" && result.Transfer != "basic" {
		return nil, errLFS
	}
	r := &result.Objects[0]
	if r.Error != nil || r.lfsObject != obj {
		return nil, errLFS
	}
	actions := r.Actions
	r.Actions = nil // transfer ownership to upload or download
	return actions, nil
}

func (g *githubImages) upload(ctx context.Context, data []byte) error {
	obj := lfsObject{fmt.Sprintf("%x", sha256.Sum256(data)), int64(len(data))}
	actions, err := g.batch(ctx, "upload", obj)
	if err != nil {
		return err
	}
	defer actions.destroy()
	if len(actions) == 0 {
		return nil
	} // The server already has this object.
	reply, err := g.request(ctx, actions["upload"], http.MethodPut, data, 64<<10)
	clear(reply)
	if err != nil {
		return err
	}
	if verify, ok := actions["verify"]; ok {
		payload, _ := json.Marshal(obj)
		reply, err = g.request(ctx, verify, http.MethodPost, payload, 64<<10)
		clear(reply)
	}
	return err
}

func (g *githubImages) download(ctx context.Context, oid string, size int64) ([]byte, error) {
	if size <= 0 || size > maxSealedImage {
		return nil, errLFS
	}
	actions, err := g.batch(ctx, "download", lfsObject{oid, size})
	if err != nil {
		return nil, err
	}
	defer actions.destroy()
	return g.request(ctx, actions["download"], http.MethodGet, nil, size)
}
