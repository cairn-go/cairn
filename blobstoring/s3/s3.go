// Package s3 stores blobs in a bucket of an S3 server, such as Garage.
package s3

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/cairn-go/cairn/blobstoring"
)

// defaultTimeout suits files of a few megabytes.
const defaultTimeout = time.Minute

// Config says how to reach the bucket. Every field but Timeout is required.
type Config struct {
	// Endpoint is the address of the server: "http://localhost:3900".
	Endpoint string
	// Region is the one the server expects in signatures.
	Region string
	// Bucket must exist. Containers share it, each under its own name.
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
	// Timeout limits each request to the server, a minute when it is zero. One that
	// fails is tried three times in all.
	Timeout time.Duration
}

func (c Config) validate() error {
	for _, field := range []struct{ name, value string }{
		{"endpoint", c.Endpoint},
		{"region", c.Region},
		{"bucket", c.Bucket},
		{"access key id", c.AccessKeyID},
		{"secret access key", c.SecretAccessKey},
	} {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("the S3 blob container has no %s", field.name)
		}
	}
	endpoint, err := url.Parse(c.Endpoint)
	if err != nil {
		return fmt.Errorf("read the S3 endpoint: %w", err)
	}
	if (endpoint.Scheme != "http" && endpoint.Scheme != "https") || endpoint.Host == "" {
		return fmt.Errorf("the S3 endpoint %q is not an HTTP address", c.Endpoint)
	}
	return nil
}

// Container is a [blobstoring.Container] whose blobs are the objects of a bucket
// under the container's name.
type Container struct {
	client *awss3.Client
	bucket string
	name   string
}

// NewContainer returns the container of the given name. It does not reach the
// server.
func NewContainer(config Config, name string) (*Container, error) {
	if err := config.validate(); err != nil {
		return nil, err
	}
	if err := blobstoring.ValidateContainerName(name); err != nil {
		return nil, err
	}
	client := awss3.New(awss3.Options{
		BaseEndpoint: aws.String(config.Endpoint),
		Region:       config.Region,
		UsePathStyle: true,
		HTTPClient:   awshttp.NewBuildableClient().WithTimeout(cmp.Or(config.Timeout, defaultTimeout)),
		Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: config.AccessKeyID, SecretAccessKey: config.SecretAccessKey}, nil
		}),
		// Not every S3 server knows the checksums that AWS makes optional.
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	})
	return &Container{client: client, bucket: config.Bucket, name: name}, nil
}

// Save implements [blobstoring.Container]. Of several calls with the same name
// at the same time, all may succeed, and the last one wins: Garage ignores the
// condition that would prevent it, If-None-Match.
func (c *Container) Save(ctx context.Context, name string, content []byte) error {
	exists, err := c.Exists(ctx, name)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("save the blob %q: %w", name, blobstoring.ErrAlreadyExists)
	}
	_, err = c.client.PutObject(ctx, &awss3.PutObjectInput{
		Bucket: &c.bucket, Key: c.key(name), Body: bytes.NewReader(content),
	})
	if err != nil {
		return fmt.Errorf("save the blob %q: %w", name, err)
	}
	return nil
}

// Get implements [blobstoring.Container].
func (c *Container) Get(ctx context.Context, name string) ([]byte, error) {
	if err := blobstoring.ValidateName(name); err != nil {
		return nil, err
	}
	object, err := c.client.GetObject(ctx, &awss3.GetObjectInput{Bucket: &c.bucket, Key: c.key(name)})
	if _, missing := errors.AsType[*types.NoSuchKey](err); missing {
		return nil, fmt.Errorf("get the blob %q: %w", name, blobstoring.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("get the blob %q: %w", name, err)
	}
	defer func() { _ = object.Body.Close() }()
	content, err := io.ReadAll(object.Body)
	if err != nil {
		return nil, fmt.Errorf("read the blob %q: %w", name, err)
	}
	return content, nil
}

// Exists implements [blobstoring.Container]. It returns false when the bucket is
// missing: S3 answers both cases alike.
func (c *Container) Exists(ctx context.Context, name string) (bool, error) {
	if err := blobstoring.ValidateName(name); err != nil {
		return false, err
	}
	_, err := c.client.HeadObject(ctx, &awss3.HeadObjectInput{Bucket: &c.bucket, Key: c.key(name)})
	if _, missing := errors.AsType[*types.NotFound](err); missing {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look for the blob %q: %w", name, err)
	}
	return true, nil
}

// Delete implements [blobstoring.Container].
func (c *Container) Delete(ctx context.Context, name string) error {
	if err := blobstoring.ValidateName(name); err != nil {
		return err
	}
	_, err := c.client.DeleteObject(ctx, &awss3.DeleteObjectInput{Bucket: &c.bucket, Key: c.key(name)})
	if err != nil {
		return fmt.Errorf("delete the blob %q: %w", name, err)
	}
	return nil
}

// key returns the key of a blob's object in the bucket.
func (c *Container) key(name string) *string {
	return aws.String(c.name + "/" + name)
}
