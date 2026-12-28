package entcore

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/cairn-go/cairn/apperror"
)

// The codes of the package's errors.
const (
	// CodeDuplicate is for a value that must be unique and is already taken.
	CodeDuplicate = "Entcore:Duplicate"
	// CodeReference is for a row that refers to one that does not exist, or whose
	// deletion would leave such a reference.
	CodeReference = "Entcore:Reference"
	// CodeConcurrency is for a change that PostgreSQL gave up because of another one made
	// at the same moment. Nothing is wrong with it: made again, it may succeed.
	CodeConcurrency = "Entcore:Concurrency"
	// CodeInvalidText is for a text that PostgreSQL cannot store, such as one with
	// a NUL character.
	CodeInvalidText = "Entcore:InvalidText"
	// CodeInvalidSorting is for a sorting that [Sort] refuses.
	CodeInvalidSorting = "Entcore:InvalidSorting"
)

// PostgreSQL's codes: https://www.postgresql.org/docs/18/errcodes-appendix.html
const (
	uniqueViolation      = "23505"
	foreignKeyViolation  = "23503"
	restrictViolation    = "23001" // a foreign key declared ON DELETE RESTRICT, since version 18
	invalidTextForServer = "22021"
	deadlockDetected     = "40P01"
	serializationFailure = "40001"
)

// Violates tells whether err comes from the violation of this unique index or
// foreign key, so that a repository can say what it means:
//
//	if entcore.Violates(err, "identity_roles_name") {
//		return apperror.New(apperror.Conflict, shared.CodeNameTaken, "…").Wrap(err)
//	}
//
// Any other violation is already a conflict application error, with a code of
// this package. In both cases PostgreSQL refuses every later statement of the
// transaction: return the error, do not go on.
func Violates(err error, constraint string) bool {
	refusal, ok := errors.AsType[*pgconn.PgError](err)
	if !ok || refusal.ConstraintName != constraint {
		return false
	}
	switch refusal.Code {
	case uniqueViolation, foreignKeyViolation, restrictViolation:
		return true
	default:
		return false
	}
}

// translate gives an application error to the failures that come from the data,
// not from the program, and keeps PostgreSQL's as its cause.
func translate(err error) error {
	refusal, ok := errors.AsType[*pgconn.PgError](err)
	if !ok {
		return err
	}
	switch refusal.Code {
	case uniqueViolation:
		return apperror.New(apperror.Conflict, CodeDuplicate, "this value is already taken").Wrap(err)
	case foreignKeyViolation, restrictViolation:
		return apperror.New(apperror.Conflict, CodeReference, "this refers to something that does not exist, or is still referred to").Wrap(err)
	case deadlockDetected, serializationFailure:
		return apperror.New(apperror.Conflict, CodeConcurrency, "someone else made a change at the same moment: try again").Wrap(err)
	case invalidTextForServer:
		return apperror.New(apperror.Validation, CodeInvalidText, "a text has a character that cannot be stored").Wrap(err)
	default:
		return err
	}
}
