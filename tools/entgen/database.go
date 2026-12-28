package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"

	_ "github.com/jackc/pgx/v5/stdlib" // the "pgx" driver
	"github.com/moby/moby/api/types/network"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// The PostgreSQL that the migrations are written for, as in the test kit.
const postgresImage = "postgres:18.7"

// startDatabase starts an empty PostgreSQL, where the migrations are replayed to
// compare their result with the schema.
func startDatabase(ctx context.Context) (db *sql.DB, stop func() error, err error) {
	const port = "5432/tcp"
	url := func(host string, port network.Port) string {
		return fmt.Sprintf("postgres://postgres:postgres@%s:%s/postgres", host, port.Port())
	}

	container, err := testcontainers.Run(ctx, postgresImage,
		testcontainers.WithLogger(log.New(io.Discard, "", 0)),
		testcontainers.WithEnv(map[string]string{"POSTGRES_PASSWORD": "postgres"}),
		testcontainers.WithExposedPorts(port),
		testcontainers.WithWaitStrategy(wait.ForSQL(port, "pgx", url)),
	)
	stopContainer := func() error { return testcontainers.TerminateContainer(container) }
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("start PostgreSQL: %w", err), stopContainer())
	}
	host, err := container.Host(ctx)
	if err != nil {
		return nil, nil, errors.Join(err, stopContainer())
	}
	mapped, err := container.MappedPort(ctx, port)
	if err != nil {
		return nil, nil, errors.Join(err, stopContainer())
	}
	db, err = sql.Open("pgx", url(host, mapped))
	if err != nil {
		return nil, nil, errors.Join(err, stopContainer())
	}
	return db, func() error { return errors.Join(db.Close(), stopContainer()) }, nil
}
