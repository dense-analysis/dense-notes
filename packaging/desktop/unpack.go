package main

import (
	"compress/zlib"
	"io"
	"strings"
)

// The packaged theme uses this same decoder. Its inputs are trusted
// embedded resources. Verify the full stream, including its checksum.
func unpackFont(src string, n int) []byte {
	r, err := zlib.NewReader(strings.NewReader(src))
	if err != nil {
		panic(err)
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r, data); err != nil {
		panic(err)
	}
	if _, err := r.Read(make([]byte, 1)); err != io.EOF {
		panic("invalid font data")
	}
	if err := r.Close(); err != nil {
		panic(err)
	}
	return data
}
