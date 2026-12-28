// Package intruder must not compile: it imports an internal layer of another module.
package intruder

import _ "github.com/cairn-go/cairn/module/testdata/modules/books/internal/domain"
