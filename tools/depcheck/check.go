package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// A Violation is an import that the rules forbid, or a package that is in no
// known place.
type Violation struct {
	// Package is the importing package, relative to the Go module.
	Package string
	// Import is the forbidden import, empty when the package itself is misplaced.
	Import string
	// Reason says which rule is broken.
	Reason string
}

func (v Violation) String() string {
	if v.Import == "" {
		return fmt.Sprintf("%s: %s", v.Package, v.Reason)
	}
	return fmt.Sprintf("%s imports %s: %s", v.Package, v.Import, v.Reason)
}

// Check returns the violations of Cairn's dependency rules in the Go module at dir,
// arranged as layout says.
func Check(dir string, layout Layout) ([]Violation, error) {
	files, module, err := load(dir)
	if err != nil {
		return nil, err
	}
	r, err := rulesFor(layout, module)
	if err != nil {
		return nil, err
	}

	var violations []Violation
	for _, f := range files {
		from := r.locate(f.pkg)
		if from.kind == nowhere {
			violations = append(violations, Violation{Package: relative(f.pkg, module), Reason: "no place in the repository's layout has this path"})
			continue
		}
		for _, imported := range f.imports {
			if reason := r.forbid(from, imported, f.test); reason != "" {
				violations = append(violations, Violation{Package: relative(f.pkg, module), Import: relative(imported, module), Reason: reason})
			}
		}
	}
	slices.SortFunc(violations, func(a, b Violation) int {
		return cmp.Or(cmp.Compare(a.Package, b.Package), cmp.Compare(a.Import, b.Import), cmp.Compare(a.Reason, b.Reason))
	})
	return slices.Compact(violations), nil
}

// files are the source files of a package, or its test files.
type files struct {
	pkg     string
	test    bool
	imports []string
}

// load returns the files of every package of the Go module at dir, and its path.
func load(dir string) (found []files, module string, err error) {
	loaded, err := packages.Load(&packages.Config{
		Mode:  packages.NeedName | packages.NeedImports | packages.NeedModule | packages.NeedForTest,
		Dir:   dir,
		Tests: true,
	}, "./...")
	if err != nil {
		return nil, "", fmt.Errorf("load the packages: %w", err)
	}

	var (
		failed []error
		source = map[string][]string{}
	)
	for _, pkg := range loaded {
		for _, e := range pkg.Errors {
			failed = append(failed, e)
		}
		if pkg.Module == nil || pkg.ForTest != "" || strings.HasSuffix(pkg.PkgPath, ".test") {
			continue
		}
		module = pkg.Module.Path
		source[pkg.PkgPath] = importsOf(pkg)
		found = append(found, files{pkg: pkg.PkgPath, imports: source[pkg.PkgPath]})
	}
	if len(failed) > 0 {
		return nil, "", fmt.Errorf("read the packages: %w", errors.Join(failed...))
	}
	if len(found) == 0 {
		return nil, "", fmt.Errorf("no Go package in %s", dir)
	}

	for _, pkg := range loaded {
		// A package compiled for the tests of another one has no test file of its own.
		if pkg.Module == nil || (pkg.PkgPath != pkg.ForTest && pkg.PkgPath != pkg.ForTest+"_test") {
			continue
		}
		// Compiled with its test files, a package lists its source files' imports too.
		tests := slices.DeleteFunc(importsOf(pkg), func(path string) bool {
			return pkg.PkgPath == pkg.ForTest && slices.Contains(source[pkg.ForTest], path)
		})
		found = append(found, files{pkg: pkg.ForTest, test: true, imports: tests})
	}
	return found, module, nil
}

func importsOf(pkg *packages.Package) []string {
	paths := make([]string, 0, len(pkg.Imports))
	for path := range pkg.Imports {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	return paths
}

// relative shortens the path of a package of the Go module, for the reader.
func relative(path, module string) string {
	return strings.TrimPrefix(path, module+"/")
}

type kind int

const (
	nowhere kind = iota
	frameworkPackage
	moduleLayer
	hostPackage
	toolPackage
)

// A place is where a package stands in the repository's layout.
type place struct {
	path   string
	kind   kind
	part   part
	module string // the import path of its root
	layer  layer
}

func (r rules) locate(path string) place {
	found := r.find(path)
	found.path = path
	return found
}

func (r rules) find(path string) place {
	for i := range r.parts {
		part := r.parts[i]
		if _, _, ok := belowAny(path, part.tools); ok {
			return place{kind: toolPackage, part: part}
		}
		if modules, inModules, ok := belowAny(path, part.modules); ok {
			name, dir, _ := strings.Cut(inModules, "/")
			for i := range r.layers {
				layer := r.layers[i]
				if name != "" && layer.holds(dir) {
					return place{kind: moduleLayer, part: part, module: modules + "/" + name, layer: layer}
				}
			}
			return place{}
		}
		if _, _, ok := belowAny(path, part.hosts); ok {
			return place{kind: hostPackage, part: part}
		}
		if _, ok := below(path, part.packages); ok && part.packages != "" {
			return place{kind: frameworkPackage, part: part}
		}
	}
	return place{}
}

// holds tells whether the folder dir of a module belongs to the layer. The
// module descriptor is the module's root alone, not the folders below it.
func (l *layer) holds(dir string) bool {
	if l.dir == "" {
		return dir == ""
	}
	_, ok := below(dir, l.dir)
	return ok
}

// forbid returns why the package at from must not import path, or nothing.
func (r rules) forbid(from place, path string, test bool) string {
	if matches(r.testOnly, path) && !test && !matches(r.testOnly, from.path) {
		return "only test files may import it"
	}
	if r.isSample(path) && !r.isSample(from.path) {
		if _, inFramework := below(from.path, r.framework); !inFramework {
			return "the samples of Cairn's tests are only for them"
		}
		if !test {
			return "only test files may import it"
		}
	}
	to := r.locate(path)
	switch {
	case to.kind == toolPackage && from.kind != toolPackage && (!test || !matches(r.testOnly, path)):
		return "the repository's tools are not part of the product"
	case to.kind != nowhere && from.kind == toolPackage && to.kind != toolPackage:
		return "the repository's tools depend on no part of the product"
	case to.part.name != from.part.name && to.part.name != "" && !slices.Contains(from.part.uses, to.part.name):
		return fmt.Sprintf("%s never imports %s", from.part.name, to.part.name)
	}

	switch from.kind {
	case frameworkPackage:
		if to.kind == moduleLayer || to.kind == hostPackage {
			return fmt.Sprintf("the packages of %s import no module and no host", from.part.name)
		}
	case hostPackage:
		if to.kind == moduleLayer && to.layer.dir != "" {
			return "a host imports only the descriptor of a module"
		}
	case moduleLayer:
		return r.forbidInModule(from, to, test)
	case nowhere, toolPackage:
	}
	return ""
}

func (r rules) forbidInModule(from, to place, test bool) string {
	layer := from.layer
	if matches(layer.denied, to.path) {
		return "the " + layer.name + " of a module must not know it"
	}
	allowed := true
	switch to.kind {
	case moduleLayer:
		names := layer.others
		if test {
			names = slices.Concat(names, layer.othersInTests)
		}
		if to.module == from.module {
			names = append(slices.Clone(layer.own), layer.name)
		}
		allowed = slices.Contains(names, to.layer.name)
	case hostPackage:
		allowed = test && layer.hostInTests
	case frameworkPackage:
		allowed = matches(layer.framework, to.path) || test && (matches(r.testOnly, to.path) || r.isSample(to.path))
	case nowhere:
		// The standard library has no domain in its paths. A misplaced package
		// of the repository is reported on its own.
		domain, _, _ := strings.Cut(to.path, "/")
		_, own := below(to.path, r.module)
		allowed = own || !strings.Contains(domain, ".") || matches(layer.external, to.path) || test && matches(r.testOnly, to.path)
	case toolPackage:
		// Refused before, but the fakes that tests may import.
		allowed = test && matches(r.testOnly, to.path)
	}
	if allowed {
		return ""
	}
	return "it is not among the imports allowed to the " + layer.name + " of a module"
}

// isSample tells whether a package is a sample of Cairn's own tests.
func (r rules) isSample(path string) bool {
	inFramework, ok := below(path, r.framework)
	return ok && slices.Contains(strings.Split(inFramework, "/"), "testdata")
}

// belowAny returns the first of dirs that holds path, and path from there.
func belowAny(path string, dirs []string) (dir, rest string, ok bool) {
	for _, dir := range dirs {
		if rest, ok := below(path, dir); ok {
			return dir, rest, true
		}
	}
	return "", "", false
}

func below(path, dir string) (string, bool) {
	if path == dir {
		return "", true
	}
	return strings.CutPrefix(path, dir+"/")
}

func matches(patterns []string, path string) bool {
	return slices.ContainsFunc(patterns, func(pattern string) bool {
		if pattern == "..." {
			return true
		}
		if dir, ok := strings.CutSuffix(pattern, "/..."); ok {
			_, ok = below(path, dir)
			return ok
		}
		return path == pattern
	})
}
