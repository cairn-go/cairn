// Package openapi writes the OpenAPI document of each module next to its React
// package, whose API client is generated from it.
//
// A host has a small command that gives its modules to [WriteDocuments].
package openapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/web"
)

// FileName is the name of the document in a module's React package.
const FileName = "openapi.json"

// WriteDocuments writes into each folder, the React package "<module>/ui" of a
// module, the document of that module's routes alone. It finds the module by the
// name of its folder. The modules are only asked for their routes: they need no
// database behind them.
func WriteDocuments(folders []string, modules ...module.Module) error {
	descriptors := make(map[string]module.Descriptor, len(modules))
	for _, m := range modules {
		descriptor := m.Descriptor()
		descriptors[descriptor.Name] = descriptor
	}
	for _, folder := range folders {
		name := filepath.Base(filepath.Dir(filepath.Clean(folder)))
		descriptor, found := descriptors[name]
		if !found {
			return fmt.Errorf("%s: the host has no module named %s", folder, name)
		}
		if descriptor.Routes == nil {
			return fmt.Errorf("%s: the module %s has no routes", folder, name)
		}
		if err := writeDocument(folder, descriptor); err != nil {
			return fmt.Errorf("%s: %w", folder, err)
		}
	}
	return nil
}

func writeDocument(folder string, descriptor module.Descriptor) (err error) {
	document, err := web.ModuleDocument(web.Config{Title: descriptor.Name, Version: "v1"}, descriptor)
	if err != nil {
		return err
	}
	var text bytes.Buffer
	if err = json.Indent(&text, document, "", "  "); err != nil {
		return fmt.Errorf("indent the document: %w", err)
	}
	text.WriteByte('\n')

	root, err := os.OpenRoot(folder)
	if err != nil {
		return fmt.Errorf("open the React package: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	if err = root.WriteFile(FileName, text.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write the document: %w", err)
	}
	return nil
}
