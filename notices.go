// Package densenotes provides the same offline legal notices to both clients.
package densenotes

import _ "embed"

//go:embed NOTICE
var Notice string

//go:embed LICENSE
var License string
