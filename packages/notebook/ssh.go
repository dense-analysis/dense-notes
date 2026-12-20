package notebook

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"dense.notes/packages/secret"
	"github.com/go-git/go-git/v5/plumbing/transport"
	gitssh "github.com/go-git/go-git/v5/plumbing/transport/ssh"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// Keep the parsed signer private to the SSH client. It contains key
// material managed by x/crypto/ssh for the lifetime of a sync.
type identity struct{ key *gitssh.PublicKeys }

func (identity) Name() string   { return gitssh.PublicKeysName }
func (identity) String() string { return gitssh.PublicKeysName }

func (a identity) ClientConfig() (*ssh.ClientConfig, error) {
	return &ssh.ClientConfig{
		User: a.key.User, Auth: []ssh.AuthMethod{ssh.PublicKeys(a.key.Signer)},
		Timeout: 12 * time.Second, HostKeyCallback: a.key.HostKeyCallback,
		HostKeyAlgorithms: a.key.HostKeyAlgorithms,
	}, nil
}

// Explicit paths must exist. A typo, unreadable file or invalid database is
// never a reason to silently switch to trusting a new host.
func knownHostFiles() ([]string, error) {
	if files := filepath.SplitList(os.Getenv("SSH_KNOWN_HOSTS")); len(files) > 0 {
		for _, path := range files {
			if _, err := os.Stat(path); err != nil {
				return nil, err
			}
		}
		return files, nil
	}
	if runtime.GOOS == "android" {
		return nil, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	var files []string
	for _, path := range []string{filepath.Join(home, ".ssh", "known_hosts"), "/etc/ssh/ssh_known_hosts"} {
		if _, err := os.Stat(path); err == nil {
			files = append(files, path)
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	return files, nil
}

// Each notebook has its own private host pins. Create each entry just once,
// before user authentication, and never replace a mismatched or damaged pin.
func pinHost(dir, host string, key ssh.PublicKey) error {
	dir = filepath.Join(dir, "ssh")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(dir, fmt.Sprintf("%x.known_hosts", sha256.Sum256([]byte(host))))
	line := []byte(knownhosts.Line([]string{host}, key) + "\n")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		stored, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Equal(stored, line) {
			return fmt.Errorf("SSH host key mismatch for %s. Verify the host with the Git provider", host)
		}
		return nil
	}
	if err != nil {
		return err
	}
	if _, err = f.Write(line); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

// Destroy the PEM data as soon as the SSH library has parsed it, before
// reading host databases or attempting a network connection.
func readSSHKey(user, path string) (*gitssh.PublicKeys, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		clear(raw)
		return nil, errors.New("cannot read SSH private key. Check its location and permissions")
	}
	pem := secret.Take(raw)
	defer pem.Destroy()
	var key *gitssh.PublicKeys
	if err := pem.WithBytes(func(data []byte) error {
		var err error
		key, err = gitssh.NewPublicKeys(user, data, "")
		return err
	}); err != nil {
		// Parser diagnostics may quote untrusted bytes from the key.
		return nil, errors.New("cannot parse SSH private key. Select a valid key without a passphrase")
	}
	return key, nil
}

func auth(dir string, s Settings) (identity, error) {
	endpoint, err := transport.NewEndpoint(s.Repository)
	if err != nil || endpoint.Protocol != "ssh" || endpoint.Password != "" {
		return identity{}, errors.New("invalid SSH repository")
	}
	user := endpoint.User
	if user == "" {
		user = "git"
	}
	path := s.KeyPath
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return identity{}, err
		}
		path = filepath.Join(home, path[2:])
	}
	key, err := readSSHKey(user, path)
	if err != nil {
		return identity{}, err
	}

	// Preserve the original Ed25519-first ordering for legacy fingerprints.
	algorithms := []string{ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384,
		ssh.KeyAlgoECDSA521, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	files, err := knownHostFiles()
	if err != nil {
		return identity{}, fmt.Errorf("read known_hosts: %w", err)
	}
	var verify ssh.HostKeyCallback
	if len(files) != 0 {
		db, err := gitssh.NewKnownHostsDb(files...)
		if err != nil {
			return identity{}, fmt.Errorf("read known_hosts: %w", err)
		}
		verify = db.HostKeyCallback()
		port := endpoint.Port
		if port <= 0 {
			port = gitssh.DefaultPort
		}
		// Negotiate an algorithm already trusted by the user, if possible.
		host := net.JoinHostPort(strings.ToLower(endpoint.Host), strconv.Itoa(port))
		if trusted := db.HostKeyAlgorithms(host); len(trusted) != 0 {
			algorithms = slices.DeleteFunc(algorithms, func(a string) bool { return !slices.Contains(trusted, a) })
			if len(algorithms) == 0 {
				return identity{}, errors.New("no supported SSH host key in known_hosts")
			}
		}
	}
	key.HostKeyAlgorithms = algorithms
	key.HostKeyCallback = func(host string, addr net.Addr, k ssh.PublicKey) error {
		host = strings.ToLower(host)
		if s.Fingerprint != "" && ssh.FingerprintSHA256(k) != s.Fingerprint {
			return fmt.Errorf("SSH host key mismatch for %s", host)
		}
		if verify != nil {
			if err := verify(host, addr, k); err != nil {
				var unknown *knownhosts.KeyError
				if !errors.As(err, &unknown) || len(unknown.Want) != 0 {
					return fmt.Errorf("SSH host %s: %w", host, err)
				}
			}
		}
		return pinHost(dir, host, k)
	}
	return identity{key}, nil
}
