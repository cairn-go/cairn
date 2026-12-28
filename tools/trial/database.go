package main

import (
	"context"
	"errors"
	"io"
	"log"

	_ "github.com/jackc/pgx/v5/stdlib" // the "pgx" driver
	"github.com/moby/moby/api/types/network"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const postgresImage = "postgres:18.7"

// startDatabase starts an empty PostgreSQL for the application, and returns its URL.
func startDatabase(ctx context.Context) (address string, stop func() error, err error) {
	const port = "5432/tcp"
	url := func(host string, port network.Port) string {
		return "postgres://postgres:postgres@" + host + ":" + port.Port() + "/postgres"
	}
	container, err := testcontainers.Run(ctx, postgresImage,
		testcontainers.WithLogger(log.New(io.Discard, "", 0)),
		testcontainers.WithEnv(map[string]string{"POSTGRES_PASSWORD": "postgres"}),
		testcontainers.WithExposedPorts(port),
		testcontainers.WithWaitStrategy(wait.ForSQL(port, "pgx", url)),
	)
	stop = func() error { return testcontainers.TerminateContainer(container) }
	if err != nil {
		return "", nil, errors.Join(err, stop())
	}
	host, err := container.Host(ctx)
	if err != nil {
		return "", nil, errors.Join(err, stop())
	}
	mapped, err := container.MappedPort(ctx, port)
	if err != nil {
		return "", nil, errors.Join(err, stop())
	}
	return url(host, mapped), stop, nil
}
