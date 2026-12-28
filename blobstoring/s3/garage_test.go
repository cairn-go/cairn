package s3_test

import (
	"strings"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/cairn-go/cairn/blobstoring/s3"
)

const (
	garageImage = "dxflrs/garage:v2.6.0"
	s3Port      = "3900/tcp"
	adminPort   = "3903/tcp"

	garageConfig = `
metadata_dir = "/var/lib/garage/meta"
data_dir = "/var/lib/garage/data"
db_engine = "sqlite"
replication_factor = 1

rpc_bind_addr = "[::]:3901"
rpc_public_addr = "127.0.0.1:3901"

[s3_api]
api_bind_addr = "[::]:3900"
s3_region = "garage"

[admin]
api_bind_addr = "[::]:3903"
`
)

// startGarage starts a server for the test, with a bucket, and returns the
// configuration that reaches it.
func startGarage(t *testing.T) s3.Config {
	t.Helper()
	config := s3.Config{
		Region:          "garage",
		Bucket:          "test",
		AccessKeyID:     "GK" + strings.Repeat("0", 24),
		SecretAccessKey: strings.Repeat("0", 64),
	}
	container, err := testcontainers.Run(t.Context(), garageImage,
		// These options create the layout, the access key and the bucket.
		testcontainers.WithCmd("/garage", "server", "--single-node", "--default-bucket"),
		testcontainers.WithEnv(map[string]string{
			"GARAGE_RPC_SECRET":         strings.Repeat("0", 64),
			"GARAGE_DEFAULT_ACCESS_KEY": config.AccessKeyID,
			"GARAGE_DEFAULT_SECRET_KEY": config.SecretAccessKey,
			"GARAGE_DEFAULT_BUCKET":     config.Bucket,
		}),
		testcontainers.WithFiles(testcontainers.ContainerFile{
			Reader: strings.NewReader(garageConfig), ContainerFilePath: "/etc/garage.toml", FileMode: 0o644,
		}),
		testcontainers.WithExposedPorts(s3Port, adminPort),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/health").WithPort(adminPort)),
	)
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatalf("start Garage: %v", err)
	}
	config.Endpoint, err = container.PortEndpoint(t.Context(), s3Port, "http")
	if err != nil {
		t.Fatalf("find the address of Garage: %v", err)
	}
	return config
}
