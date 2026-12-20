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

	"github.com/go-git/go-git/v5/plumbing/transport"
	"golang.org/x/crypto/ssh"
)

const lfsJSON = "application/vnd.git-lfs+json"

var githubRepo = regexp.MustCompile("^[A-Za-z0-9_-]+/[A-Za-z0-9_.-]+$")
var errLFS = errors.New("GitHub LFS transfer failed")

type lfsAction struct {
	Href   string
	Header map[string]string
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
	grants map[string]lfsAction
}

func githubLFS(s Settings, key identity) imageLFS {
	ep, err := transport.NewEndpoint(s.Repository)
	if err != nil || ep.Protocol != "ssh" {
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
		grants: map[string]lfsAction{}}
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
	data, err := io.ReadAll(io.LimitReader(reader, 65537))
	if err != nil || len(data) > 65536 || session.Wait() != nil || json.Unmarshal(data, &a) != nil || a.Header["Authorization"] == "" {
		return a, errLFS
	}
	if a.Href == "" {
		a.Href = "https://github.com/" + g.repo + "/info/lfs"
	}
	u, err := url.Parse(a.Href)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host != "github.com" || !strings.EqualFold(strings.TrimSuffix(u.Path, "/"), "/"+g.repo+"/info/lfs") || u.RawQuery != "" || u.Fragment != "" {
		return a, errLFS
	}
	g.grants[operation] = a
	return a, nil
}

func (g *githubImages) request(ctx context.Context, action lfsAction, method string, payload []byte, limit int64) ([]byte, error) {
	u, err := url.Parse(action.Href)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return nil, errLFS
	}
	host := strings.ToLower(u.Hostname())
	if host != "github.com" && !strings.HasSuffix(host, ".github.com") && !strings.HasSuffix(host, ".githubusercontent.com") &&
		!(strings.Contains(host, ".s3") && strings.HasSuffix(host, ".amazonaws.com")) && !strings.HasSuffix(host, ".blob.core.windows.net") {
		return nil, errLFS
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(payload))
	if err != nil {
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
		req.Header.Set(k, v)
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
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(body)) > limit {
		return nil, errLFS
	}
	return body, nil
}

func (g *githubImages) batch(ctx context.Context, operation string, obj lfsObject) (map[string]lfsAction, error) {
	grant, err := g.grant(ctx, operation)
	if err != nil {
		return nil, err
	}
	grant.Href = strings.TrimSuffix(grant.Href, "/") + "/objects/batch"
	payload, _ := json.Marshal(map[string]any{"operation": operation, "transfers": []string{"basic"}, "ref": map[string]string{"name": g.ref}, "objects": []lfsObject{obj}})
	data, err := g.request(ctx, grant, http.MethodPost, payload, 128<<10)
	if err != nil {
		return nil, err
	}
	var result struct {
		Transfer string
		Objects  []struct {
			lfsObject
			Actions map[string]lfsAction
			Error   *json.RawMessage
		}
	}
	if json.Unmarshal(data, &result) != nil || len(result.Objects) != 1 || result.Transfer != "" && result.Transfer != "basic" {
		return nil, errLFS
	}
	r := result.Objects[0]
	if r.Error != nil || r.lfsObject != obj {
		return nil, errLFS
	}
	return r.Actions, nil
}

func (g *githubImages) upload(ctx context.Context, data []byte) error {
	obj := lfsObject{fmt.Sprintf("%x", sha256.Sum256(data)), int64(len(data))}
	actions, err := g.batch(ctx, "upload", obj)
	if err != nil {
		return err
	}
	if len(actions) == 0 {
		return nil
	} // The server already has this object.
	if _, err = g.request(ctx, actions["upload"], http.MethodPut, data, 64<<10); err != nil {
		return err
	}
	if verify, ok := actions["verify"]; ok {
		payload, _ := json.Marshal(obj)
		_, err = g.request(ctx, verify, http.MethodPost, payload, 64<<10)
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
	return g.request(ctx, actions["download"], http.MethodGet, nil, size)
}
