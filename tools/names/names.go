package main

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
	"strings"
)

// refusedNames are the names that a file may not hold, whatever their case and even
// inside a longer word. The zero value refuses none.
type refusedNames struct {
	pattern *regexp.Regexp
}

// readNames reads a list of names, one per line.
func readNames(list string) ([]string, error) {
	var names []string
	for line := range strings.Lines(list) {
		if name := strings.TrimSpace(line); name != "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil, errors.New("it holds no name")
	}
	return names, nil
}

func refusing(names ...string) refusedNames {
	if len(names) == 0 {
		return refusedNames{}
	}
	// The longest first: a name may hold another, and is hidden whole.
	names = slices.SortedFunc(slices.Values(names), func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	for i, name := range names {
		names[i] = regexp.QuoteMeta(name)
	}
	return refusedNames{regexp.MustCompile("(?i)" + strings.Join(names, "|"))}
}

func (r refusedNames) in(text []byte) bool {
	return r.pattern != nil && r.pattern.Match(text)
}

// hide returns text without the names, for what the command prints: its output, such as
// the log of a public CI, must not publish them either.
func (r refusedNames) hide(text string) string {
	if r.pattern == nil {
		return text
	}
	return r.pattern.ReplaceAllLiteralString(text, "***")
}
