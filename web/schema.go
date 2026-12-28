package web

import (
	"reflect"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

// schemaName names a type in the OpenAPI document. A DTO carries its module, as
// "Identity.RoleDto", so that two modules may have DTOs of the same name. The
// arguments of a generic type follow it: "PagedResultDto-Identity.RoleDto".
//
// A type without a name keeps the one huma derives from its operation.
func schemaName(t reflect.Type, hint string) string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Name() == "" {
		return huma.DefaultSchemaNamer(t, hint)
	}
	// reflect writes the arguments of a generic type with their full paths:
	// "PagedResultDto[github.com/…/identity/contracts.RoleDto]".
	full := strings.ReplaceAll(t.PkgPath()+"."+t.Name(), "[]", "List[")
	parts := strings.FieldsFunc(full, func(r rune) bool { return strings.ContainsRune("[]*,", r) })
	names := make([]string, 0, len(parts))
	for _, part := range parts {
		dot := strings.LastIndex(part, ".")
		name := capitalized(part[dot+1:])
		if dot > 0 {
			if owner := moduleOf(part[:dot]); owner != "" {
				name = owner + "." + name
			}
		}
		names = append(names, name)
	}
	return strings.Join(names, "-")
}

// moduleOf returns the name, in Go's casing, of the module that a package
// belongs to, empty outside modules. Every module is in a folder named modules.
func moduleOf(path string) string {
	const modules = "/modules/"
	start := strings.LastIndex(path, modules)
	if start < 0 {
		return ""
	}
	folder, _, _ := strings.Cut(path[start+len(modules):], "/")
	var name strings.Builder
	for word := range strings.SplitSeq(folder, "-") {
		name.WriteString(capitalized(word))
	}
	return name.String()
}

func capitalized(word string) string {
	if word == "" {
		return ""
	}
	return strings.ToUpper(word[:1]) + word[1:]
}
