package authorization_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/module"
)

// The definitions of two modules, three levels deep for the first.
var (
	library = authorization.PermissionGroup{Name: "Library", Permissions: []authorization.Permission{
		{Name: "Library.Books", Children: []authorization.Permission{
			{Name: "Library.Books.Update", Children: []authorization.Permission{{Name: "Library.Books.Update.Price"}}},
			{Name: "Library.Books.Delete"},
		}},
		{Name: "Library.Authors"},
	}}
	shop = authorization.PermissionGroup{Name: "Shop", Permissions: []authorization.Permission{{Name: "Shop.Orders"}}}
)

type fakeModule struct{ descriptor module.Descriptor }

func (m fakeModule) Descriptor() module.Descriptor { return m.descriptor }

// newRegistry fills a registry as a host does, from its modules.
func newRegistry(t *testing.T) *authorization.Registry {
	t.Helper()
	app, err := module.Compose(
		fakeModule{module.Descriptor{Name: "library", Permissions: []authorization.PermissionGroup{library}}},
		fakeModule{module.Descriptor{Name: "shop", Permissions: []authorization.PermissionGroup{shop}}},
	)
	if err != nil {
		t.Fatalf("Compose: %v", err)
	}
	registry := authorization.NewRegistry()
	for _, m := range app.Modules() {
		if err := registry.Add(m.Permissions...); err != nil {
			t.Fatalf("add the permissions of %s: %v", m.Name, err)
		}
	}
	return registry
}

func TestRegistryListsTheGroupsOfEveryModuleInOrder(t *testing.T) {
	want := []authorization.PermissionGroup{library, shop}
	if diff := cmp.Diff(want, newRegistry(t).Groups()); diff != "" {
		t.Errorf("Groups (-want +got):\n%s", diff)
	}
}

func TestRegistryKnowsWhatIsDefined(t *testing.T) {
	registry := newRegistry(t)
	for name, want := range map[string]bool{
		"Library.Books": true, "Library.Books.Update.Price": true, "Shop.Orders": true,
		"Library": false, "library.books": false, "": false,
	} {
		if got := registry.IsDefined(name); got != want {
			t.Errorf("IsDefined(%q) = %t, want %t", name, got, want)
		}
	}
}

func TestRegistryRefusesInvalidDefinitions(t *testing.T) {
	tests := map[string]struct {
		group authorization.PermissionGroup
		want  string // what the error names
	}{
		"group of another module": {authorization.PermissionGroup{Name: "Library"}, "Library"},
		"permission of another module, below another parent": {
			authorization.PermissionGroup{Name: "Archive", Permissions: []authorization.Permission{
				{Name: "Archive.Books", Children: []authorization.Permission{{Name: "Library.Books.Delete"}}},
			}},
			"Library.Books.Delete",
		},
		"permission twice in one group": {
			authorization.PermissionGroup{Name: "Archive", Permissions: []authorization.Permission{{Name: "Archive.Books"}, {Name: "Archive.Books"}}},
			"Archive.Books",
		},
		"group without a name":      {authorization.PermissionGroup{}, "no name"},
		"permission without a name": {authorization.PermissionGroup{Name: "Archive", Permissions: []authorization.Permission{{}}}, "Archive"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			err := newRegistry(t).Add(test.group)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("Add = %v, want an error naming %q", err, test.want)
			}
		})
	}
}
