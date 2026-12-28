package hosting

import (
	"context"
	"errors"
	"time"

	"github.com/cairn-go/cairn/blobstoring"
	"github.com/cairn-go/cairn/blobstoring/s3"
)

// A BlobStore opens the container of one use of the files, such as "pictures". It connects
// to nothing.
type BlobStore func(container string) (blobstoring.Container, error)

// storageTimeout is short: a module may save a blob in a unit of work, whose locks others
// wait for. The files are of a few megabytes at most.
const storageTimeout = 5 * time.Second

// Blobs returns the container of one use of the files, such as "pictures", in the bucket of
// an S3 server. An application whose modules ask for one has the settings S3_ENDPOINT,
// S3_REGION, S3_BUCKET, S3_ACCESS_KEY_ID and S3_SECRET_ACCESS_KEY, all required to serve. In
// a host that does not serve, using the container fails.
func (s Services) Blobs(container string) (blobstoring.Container, error) {
	if s.blobs != nil {
		return s.blobs(container)
	}
	if s.Settings.lookup == nil {
		return missingContainer{}, nil
	}
	config := s3.Config{Timeout: storageTimeout}
	var err error
	if config.Endpoint, err = s.Settings.requireAddress("S3_ENDPOINT"); err != nil {
		return nil, err
	}
	for _, setting := range []struct {
		name  string
		value *string
	}{
		{"S3_REGION", &config.Region},
		{"S3_BUCKET", &config.Bucket},
		{"S3_ACCESS_KEY_ID", &config.AccessKeyID},
		{"S3_SECRET_ACCESS_KEY", &config.SecretAccessKey},
	} {
		if *setting.value, err = s.Settings.Require(setting.name); err != nil {
			return nil, err
		}
	}
	return s3.NewContainer(config, container)
}

var errNoBlobs = errors.New("hosting: this host has no settings for the files")

type missingContainer struct{}

func (missingContainer) Save(context.Context, string, []byte) error { return errNoBlobs }

func (missingContainer) Get(context.Context, string) ([]byte, error) { return nil, errNoBlobs }

func (missingContainer) Exists(context.Context, string) (bool, error) { return false, errNoBlobs }

func (missingContainer) Delete(context.Context, string) error { return errNoBlobs }
