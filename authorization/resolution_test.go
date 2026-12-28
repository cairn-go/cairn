package authorization_test

import (
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestAPermissionIsEffectiveOnlyWithAllItsAncestors(t *testing.T) {
	tests := map[string]struct {
		permission string
		grants     []string
		want       bool
	}{
		"granted, at the top":                  {"Library.Books", []string{"Library.Books"}, true},
		"not granted":                          {"Library.Books", nil, false},
		"granted with all its ancestors":       {"Library.Books.Update.Price", []string{"Library.Books.Update.Price", "Library.Books", "Library.Books.Update"}, true},
		"granted without its parent":           {"Library.Books.Update.Price", []string{"Library.Books.Update.Price", "Library.Books"}, false},
		"granted without its parent's parent":  {"Library.Books.Update.Price", []string{"Library.Books.Update.Price", "Library.Books.Update"}, false},
		"a parent does not give its children":  {"Library.Books.Delete", []string{"Library.Books"}, false},
		"a sibling does not matter":            {"Library.Books.Delete", []string{"Library.Books", "Library.Books.Delete"}, true},
		"not defined, though the store has it": {"Library.Removed", []string{"Library.Removed"}, false},
		"written in another case":              {"library.books", []string{"library.books", "Library.Books"}, false},
	}
	registry := newRegistry(t)
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			granted := func(name string) bool { return slices.Contains(test.grants, name) }
			if got := registry.IsEffective(test.permission, granted); got != test.want {
				t.Errorf("IsEffective(%s) with %q = %t, want %t", test.permission, test.grants, got, test.want)
			}
		})
	}
}

func TestAncestorsAndDescendantsOfAPermission(t *testing.T) {
	tests := map[string]struct {
		permission             string
		ancestors, descendants []string
	}{
		"top":         {"Library.Books", nil, []string{"Library.Books.Update", "Library.Books.Update.Price", "Library.Books.Delete"}},
		"middle":      {"Library.Books.Update", []string{"Library.Books"}, []string{"Library.Books.Update.Price"}},
		"bottom":      {"Library.Books.Update.Price", []string{"Library.Books.Update", "Library.Books"}, nil},
		"not defined": {"Library.Removed", nil, nil},
	}
	registry := newRegistry(t)
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if diff := cmp.Diff(test.ancestors, registry.Ancestors(test.permission)); diff != "" {
				t.Errorf("Ancestors (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(test.descendants, registry.Descendants(test.permission)); diff != "" {
				t.Errorf("Descendants (-want +got):\n%s", diff)
			}
		})
	}
}
