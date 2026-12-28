// Package entcore is what the modules' persistence with ent has in common: ent
// clients that work in the unit of work, the audit columns, paging and sorting,
// PostgreSQL's violations as application errors, and the migrations. It is the
// counterpart of ABP's Volo.Abp.EntityFrameworkCore.
//
// Only the ent layer of a module uses it, and the host, which opens the database
// and applies the migrations. The modules in testdata/modules show how.
package entcore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/stdlib"
)

// Open returns the PostgreSQL database at url, for one pool that the whole
// application shares. It connects at the first use. The times read from it are
// in UTC.
func Open(url string) (*sql.DB, error) {
	if url == "" {
		return nil, errors.New("entcore: the database's URL is empty")
	}
	config, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("entcore: read the database's URL: %w", err)
	}
	return stdlib.OpenDB(*config, stdlib.OptionAfterConnect(readTimesInUTC)), nil
}

func readTimesInUTC(_ context.Context, conn *pgx.Conn) error {
	conn.TypeMap().RegisterType(&pgtype.Type{
		Name:  "timestamptz",
		OID:   pgtype.TimestamptzOID,
		Codec: &pgtype.TimestamptzCodec{ScanLocation: time.UTC},
	})
	return nil
}
