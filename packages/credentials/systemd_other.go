//go:build !linux && !android && !ios

package credentials

// These platforms always use their native keychain.
func UserCredential(string, []byte, bool) ([]byte, error) { return nil, ErrUnavailable }
