package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Keep Go-GL's complete required API. Fyne uses no optional GL extensions.
// Strip the unused extension wrappers together with their loader assignments,
// so a future dependency on one fails at compile time.
func trimGL(dir string) error {
	// Counts from the pinned generator output. Review both APIs if a
	// module update changes which functions the driver must provide.
	for pkg, required := range map[string]int{"v2.1/gl": 551, "v3.1/gles2": 314} {
		path := filepath.Join(dir, pkg, "package.go")
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		core, err := coreBindings(data, required)
		if err != nil {
			return fmt.Errorf("%s: %w", pkg, err)
		}
		if err = os.WriteFile(path, core, 0600); err != nil {
			return err
		}
	}
	return nil
}

// The generated loader checks for nil immediately after each mandatory
// lookup. Retain those pointers, their wrappers and the checks themselves.
func coreBindings(data []byte, want int) ([]byte, error) {
	required := regexp.MustCompile(`(?m)^\tif (gp\w+) == nil`)
	variable := regexp.MustCompile(`(?m)^\t(gp\w+)\s+(?:C\.|= ).*\n`)
	wrapper := regexp.MustCompile(`(?ms)^func (?:[A-Z]\w*)\([^\n]*\{.*?^\}\n`)
	pointer := regexp.MustCompile(`\bgp\w+\b`)
	full := bytes.Index(data, []byte("func InitWithProcAddrFunc("))
	if full < 0 {
		return nil, fmt.Errorf("missing GL initialization")
	}
	keep := map[string]bool{}
	for _, m := range required.FindAllSubmatch(data[full:], -1) {
		keep[string(m[1])] = true
	}
	if len(keep) != want {
		return nil, fmt.Errorf("expected %d mandatory GL calls, found %d", want, len(keep))
	}
	prefix := wrapper.ReplaceAllFunc(data[:full], func(body []byte) []byte {
		for _, name := range pointer.FindAll(body, -1) {
			if !keep[string(name)] {
				return nil
			}
		}
		return body
	})
	data = variable.ReplaceAllFunc(append(prefix, data[full:]...), func(line []byte) []byte {
		if keep[strings.Fields(string(line))[0]] {
			return line
		}
		return nil
	})
	return data, nil
}
