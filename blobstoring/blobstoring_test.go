package blobstoring_test

import (
	"net/http"
	"testing"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/blobstoring"
)

func TestValidateNameAcceptsFoldersAndAnyCharacter(t *testing.T) {
	for _, name := range []string{"logo", "logo.png", "2026/12/logo.png", "Zoé & co n#1?.png", "..logo", "a..b"} {
		if err := blobstoring.ValidateName(name); err != nil {
			t.Errorf("ValidateName(%q): %v", name, err)
		}
	}
}

func TestValidateContainerName(t *testing.T) {
	if err := blobstoring.ValidateContainerName("book-covers"); err != nil {
		t.Errorf("ValidateContainerName: %v", err)
	}
	for _, name := range []string{"", " ", ".", "..", "/logos", "logos/", "books/covers", "../logos"} {
		if err := blobstoring.ValidateContainerName(name); err == nil {
			t.Errorf("ValidateContainerName(%q) succeeded, want an error", name)
		}
	}
}

func TestErrorsHaveAnHTTPStatus(t *testing.T) {
	if status := apperror.HTTPStatus(blobstoring.ErrNotFound); status != http.StatusNotFound {
		t.Errorf("a missing blob is answered with %d, want 404", status)
	}
	if status := apperror.HTTPStatus(blobstoring.ErrAlreadyExists); status != http.StatusConflict {
		t.Errorf("a taken name is answered with %d, want 409", status)
	}
}
