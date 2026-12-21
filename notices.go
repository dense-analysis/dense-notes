// Package densenotes provides the same offline legal notices to both clients.
package densenotes

import (
	_ "embed"
	"strings"
)

//go:embed NOTICE
var Notice string

//go:embed LICENSE
var License string

// Version reads the same release stamp that appears in the offline credits.
func Version() string {
	title, _, _ := strings.Cut(Notice, "\n")
	return strings.TrimPrefix(title, "Dense Notes ")
}
