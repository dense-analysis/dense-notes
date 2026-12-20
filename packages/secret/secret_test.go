package secret

import (
	"bytes"
	"encoding"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"testing"
)

func TestRedaction(t *testing.T) {
	const marker = "NeverLog-Me!781"
	s := FromString(marker)
	defer s.Destroy()
	check := func(message string) {
		t.Helper()
		for _, leaked := range []string{marker, hex.EncodeToString([]byte(marker)), fmt.Sprint([]byte(marker))[1:18]} {
			if strings.Contains(message, leaked) {
				t.Fatal("secret exposed")
			}
		}
	}
	type envelope struct {
		Password   *SecretString
		Token      SecretString
		unexported SecretString
	}
	nested := envelope{s, *s, *s}
	for _, value := range []any{s, *s, nested, &nested, []any{nested}, map[string]any{"x": s}} {
		for _, verb := range []string{"%v", "%#v", "%+v", "%q", "%s", "%x", "%X", "%d", "%#.5v"} {
			check(fmt.Sprintf(verb, value))
		}
		check(fmt.Errorf("failure with %v", value).Error())
	}
	if s.String() != redacted || s.GoString() != redacted {
		t.Fatal("unexpected string conversion")
	}
	for _, marshal := range []func(any) ([]byte, error){json.Marshal, xml.Marshal} {
		data, err := marshal(nested)
		if err != nil || !bytes.Contains(data, []byte(redacted)) {
			t.Fatal("missing redaction", err)
		}
		check(string(data))
	}
	var format encoding.TextMarshaler = s
	data, _ := format.MarshalText()
	check(string(data))
	var log bytes.Buffer
	for _, handler := range []slog.Handler{slog.NewTextHandler(&log, nil), slog.NewJSONHandler(&log, nil)} {
		slog.New(handler).Error("test", "key", s, "copy", *s, "nested", nested)
	}
	check(log.String())
}

func TestLifetime(t *testing.T) {
	b := []byte("synthetic")
	s := Take(b)
	if !bytes.Equal(b, make([]byte, len(b))) {
		t.Fatal("source left intact")
	}
	alias := *s
	clone, err := s.Clone()
	if err != nil {
		t.Fatal(err)
	}
	defer clone.Destroy()
	alias.Destroy()
	s.Destroy()
	for _, bad := range []*SecretString{s, &alias, {}, nil} {
		if bad.Len() != 0 || bad.WithBytes(func([]byte) error { t.Fatal("borrow after destruction"); return nil }) == nil {
			t.Fatal("invalid secret still available")
		}
		if _, err := bad.Clone(); err == nil {
			t.Fatal("cloned invalid secret")
		}
		bad.Destroy()
	}
	if err := clone.WithString(func(v string) error {
		if v != "synthetic" {
			t.Fatal("clone lost content")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestBorrowAndDestruction(t *testing.T) {
	s := FromString("test")
	defer s.Destroy()
	if s.state.mem.data == nil {
		t.Fatal("missing secret")
	}
	entered := make(chan struct{})
	resume := make(chan struct{})
	result := make(chan error)
	go func() {
		result <- s.WithBytes(func(data []byte) error {
			close(entered)
			<-resume
			runtime.GC()
			if !bytes.Equal(data, []byte("test")) {
				return errors.New("use after free")
			}
			return nil
		})
	}()
	<-entered
	done := make(chan struct{})
	go func() { s.Destroy(); close(done) }()
	close(resume)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	<-done
	if s.Len() != 0 {
		t.Fatal("destruction did not complete")
	}
}

func TestFailureAndPanic(t *testing.T) {
	fail := errors.New("cancelled")
	if v, err := Build(32, func(b []byte) error { b[0] = 1; return fail }); v != nil || !errors.Is(err, fail) {
		t.Fatal("returned failed value")
	}
	s := FromString("test")
	defer s.Destroy()
	for _, f := range []func(){
		func() { _, _ = Build(8, func([]byte) error { panic(fail) }) },
		func() { _ = s.WithBytes(func([]byte) error { panic(fail) }) },
	} {
		func() {
			defer func() {
				if recover() != fail {
					t.Fatal("lost panic")
				}
			}()
			f()
		}()
	}
	if err := s.WithBytes(func([]byte) error { return fail }); err != fail {
		t.Fatal("borrow failed to propagate error")
	}
	if s.Len() != 4 {
		t.Fatal("lost secret after failure")
	}
	// Model denied memory mapping. Inspect only the Go fallback after release.
	buf := []byte("wipe me")
	m := memory{data: buf}
	m.release()
	if !bytes.Equal(buf, make([]byte, len(buf))) {
		t.Fatal("heap fallback left uncleared")
	}
}
