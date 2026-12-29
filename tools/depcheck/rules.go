package main

import (
	"errors"
	"path"
	"strings"
)

// A Layout says where things are in the repository of an application, or in that of
// Cairn. A place is a folder, or the import path of another Go module: a path
// whose first element has a dot, such as "example.com/framework". As in Go commands,
// "./" in front makes it a folder in any case.
type Layout struct {
	// Framework holds Cairn's packages. The rest of Cairn is found below it.
	Framework string
	// Modules are the folders that hold the application's modules, one folder each.
	Modules []string
	// Hosts are the folders of the application's hosts.
	Hosts []string
	// Tools are the folders of the repository's own tools.
	Tools []string
	// TestOnly are other packages that only test files may import, from anywhere, such
	// as the fake of a service. A path ending in "/..." also covers those below.
	TestOnly []string
}

// rules say which packages each place of a repository may import. All paths are
// import paths. As in Go commands, a path ending in "/..." also covers the
// packages below it, and "..." covers everything.
type rules struct {
	// module is the path of the repository's Go module.
	module string
	// parts are Cairn, and the application built on it.
	parts []part
	// layers are the layers of a module, the same in every part.
	layers []layer
	// testOnly are the packages that only test files may import, from anywhere.
	testOnly []string
	// framework holds Cairn's packages. Those in a folder named testdata are the
	// samples of its tests, which nothing else imports.
	framework string
}

// A part is Cairn or the application.
type part struct {
	name string
	// packages holds the packages that are a framework for the modules, if the part
	// has some. The other places of the part, below it, are not among them.
	packages string
	// modules are the folders that hold the part's modules, one folder each.
	modules []string
	// hosts are the folders of the part's hosts.
	hosts []string
	// tools are the folders of the part's tools.
	tools []string
	// uses names the other parts that this one may import.
	uses []string
}

// A layer is a package of a module, with the packages below it.
type layer struct {
	name string
	// dir is the layer's folder in the module, empty for the module descriptor.
	dir string
	// own names the other layers of the same module that this one may import.
	own []string
	// others names the layers of other modules that this one may import.
	others []string
	// othersInTests names those that only its test files may import.
	othersInTests []string
	// hostInTests lets its test files import the host of its part.
	hostInTests bool
	// framework lists the framework packages it may import.
	framework []string
	// external lists the packages of other Go modules it may import.
	external []string
	// denied lists packages it must not import, whatever the lists above say.
	// The standard library is only restricted by this list.
	denied []string
}

// The layers of a module, by their names in ABP.
const (
	descriptor           = "module descriptor"
	domainShared         = "Domain.Shared"
	domain               = "Domain"
	applicationContracts = "Application.Contracts"
	application          = "Application"
	entLayer             = "ent layer"
	httpAPI              = "HttpApi"
	provider             = "provider"
)

// rulesFor returns Cairn's rules, in the Go module of this path with this layout.
func rulesFor(layout Layout, module string) (rules, error) {
	if layout.Framework == "" {
		return rules{}, errors.New("the place of the framework is required")
	}
	inModule := func(places []string) []string {
		paths := make([]string, 0, len(places))
		for _, place := range places {
			paths = append(paths, importPath(place, module))
		}
		return paths
	}
	framework := importPath(layout.Framework, module)
	cairn := func(name string) string { return path.Join(framework, name) }

	return rules{
		module: module,
		parts: []part{
			// First: Cairn's packages may be the whole Go module.
			{
				name: "the application", modules: inModule(layout.Modules), hosts: inModule(layout.Hosts),
				tools: inModule(layout.Tools), uses: []string{"Cairn"},
			},
			{
				name: "Cairn", packages: framework, modules: []string{cairn("modules")},
				// The package that the hosts of applications start from puts its modules
				// together, and its commands use it.
				hosts: []string{cairn("hosting"), cairn("cmd")}, tools: []string{cairn("tools")},
			},
		},
		layers: moduleLayers(cairn),
		testOnly: append(inModule(layout.TestOnly),
			cairn("testkit/..."), "github.com/google/go-cmp/..."),
		framework: framework,
	}, nil
}

// importPath returns the import path of a place of a [Layout].
func importPath(place, module string) string {
	first, _, _ := strings.Cut(place, "/")
	if strings.Trim(first, ".") != "" && strings.Contains(first, ".") {
		return place
	}
	return path.Join(module, place)
}

// moduleLayers are the layers of a module. They are Cairn's rules, not settings.
// cairn gives the import path of a package of Cairn.
func moduleLayers(cairn func(name string) string) []layer {
	const (
		everything = "..."
		ent        = "entgo.io/ent/..."
		atlas      = "ariga.io/atlas/..."
		pgx        = "github.com/jackc/pgx/v5/..."
		huma       = "github.com/danielgtaylor/huma/v2/..."
		sql        = "database/sql/..."
	)
	// What the standard library offers to reach the outside world.
	infrastructure := []string{sql, "net", "net/http/...", "net/rpc/...", "net/smtp", "os/...", "syscall"}

	return []layer{
		{
			name:          descriptor,
			own:           []string{domainShared, domain, applicationContracts, application, entLayer, httpAPI, provider},
			others:        []string{domainShared, applicationContracts},
			othersInTests: []string{descriptor},
			hostInTests:   true,
			framework:     []string{everything},
			external:      []string{everything},
			denied:        []string{ent, atlas},
		},
		{
			name:      domainShared,
			dir:       "shared",
			others:    []string{domainShared},
			framework: []string{cairn("apperror"), cairn("validation")},
			denied:    infrastructure,
		},
		{
			name:      applicationContracts,
			dir:       "contracts",
			own:       []string{domainShared},
			others:    []string{domainShared, applicationContracts},
			framework: []string{cairn("apperror"), cairn("authorization"), cairn("ddd"), cairn("validation")},
			denied:    infrastructure,
		},
		{
			name:      domain,
			dir:       "internal/domain",
			own:       []string{domainShared},
			others:    []string{domainShared},
			framework: []string{cairn("apperror"), cairn("ddd"), cairn("events"), cairn("validation")},
			denied:    infrastructure,
		},
		{
			name:   application,
			dir:    "internal/application",
			own:    []string{domainShared, domain, applicationContracts},
			others: []string{domainShared, applicationContracts},
			// Only what does not touch the outside world: the providers of
			// blob storing and emailing, below their package, are left out.
			framework: []string{
				cairn("apperror"), cairn("authorization"), cairn("blobstoring"), cairn("ddd"), cairn("emailing"),
				cairn("events"), cairn("security"), cairn("uow"), cairn("validation"),
			},
			denied: infrastructure,
		},
		{
			name:      entLayer,
			dir:       "internal/ent",
			own:       []string{domainShared, domain},
			others:    []string{domainShared},
			framework: []string{everything},
			external:  []string{everything},
			denied:    []string{huma, cairn("web/...")},
		},
		{
			name:      httpAPI,
			dir:       "internal/httpapi",
			own:       []string{domainShared, applicationContracts},
			others:    []string{domainShared, applicationContracts},
			framework: []string{everything},
			external:  []string{everything},
			denied:    []string{ent, atlas, pgx, sql, cairn("entcore/...")},
		},
		{
			// What the domain asks of a service outside, such as GitHub: the
			// counterpart of the ent layer for what is not in the database.
			name:      provider,
			dir:       "internal/providers",
			own:       []string{domainShared, domain},
			others:    []string{domainShared},
			framework: []string{everything},
			external:  []string{everything},
			denied:    []string{huma, cairn("web/..."), ent, atlas, pgx, sql, cairn("entcore/...")},
		},
	}
}
