package entcore

import (
	"database/sql"
	"database/sql/driver"
	"fmt"
	"uuid"
)

// ID is the type of the ids in an ent schema, which cannot use [uuid.UUID]
// itself:
//
//	field.UUID("id", entcore.ID{}).Immutable()
//
// It never leaves the ent layer. A repository converts it: entcore.ID(book.ID())
// to write, uuid.UUID(row.ID) to read. The nil id stands for NULL when read.
type ID uuid.UUID

// Value implements [driver.Valuer].
func (id ID) Value() (driver.Value, error) { return id.String(), nil }

// Scan implements [sql.Scanner].
func (id *ID) Scan(value any) error {
	var scanned sql.Null[uuid.UUID]
	if err := scanned.Scan(value); err != nil {
		return fmt.Errorf("entcore: read an id: %w", err)
	}
	*id = ID(scanned.V)
	return nil
}

// String returns the usual form of the id.
func (id ID) String() string { return uuid.UUID(id).String() }
