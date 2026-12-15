// Package s3store keeps the media library's files in an S3-compatible bucket (ADR 0083): Cellar, MinIO,
// Garage, AWS. It is a media.Storage and a media.Cache, so that several instances, which cannot share a
// disk, share the originals and the renditions made from them.
//
// The bucket is operator infrastructure named in the environment, like the database; its address is never
// chosen by content or by a user, so the connection is not an outgoing request in the sense of
// core/outbound (ADR 0077). Files are never served from the bucket: the server reads them and answers
// with its own headers (ADR 0049), so the bucket stays private and needs no public policy.
package s3store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/rubrel/rubrel/core/media"
)

// Config is where the bucket is and how to sign in to it.
type Config struct {
	// Endpoint is the address of the service, such as https://cellar-c2.services.clever-cloud.com or
	// http://minio:9000. Requests are path-style (https://endpoint/bucket/key): every S3-compatible
	// service accepts it, and it needs no wildcard certificate nor DNS entry per bucket.
	Endpoint string
	// Region is the signing region; services that ignore it accept any. Default "us-east-1".
	Region string
	Bucket string
	// Prefix is put before every key, to share a bucket with something else: "rubrel/", for instance.
	Prefix    string
	AccessKey string
	SecretKey string
}

// Store is a bucket. It is safe for concurrent use.
type Store struct {
	client *minio.Client
	bucket string
	prefix string
}

// partSize bounds what an upload of unknown size holds in memory: one part, uploaded before the next is
// read. The server's memory budget is 128 MiB (ADR 0058).
const partSize = 8 << 20

// opTimeout bounds the calls that carry no file: a check, a deletion.
const opTimeout = 10 * time.Second

// New connects to the bucket, which must exist, and checks that the credentials reach it. The errors name
// what is wrong without repeating a key.
func New(ctx context.Context, cfg Config) (*Store, error) {
	u, err := cfg.parse()
	if err != nil {
		return nil, err
	}
	client, err := minio.New(u.Host, &minio.Options{
		Creds:        credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure:       u.Scheme == "https",
		Region:       cmpDefault(cfg.Region, "us-east-1"),
		BucketLookup: minio.BucketLookupPath,
	})
	if err != nil {
		return nil, fmt.Errorf("the endpoint is not usable: %w", err)
	}
	s := &Store{client: client, bucket: cfg.Bucket, prefix: cfg.Prefix}
	if err := s.Ping(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

// Validate reports what is wrong with the configuration, without connecting.
func (cfg Config) Validate() error {
	_, err := cfg.parse()
	return err
}

// parse checks the configuration and returns the endpoint.
func (cfg Config) parse() (*url.URL, error) {
	u, err := url.Parse(cfg.Endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("the endpoint must be an address such as https://s3.example.com, without path")
	}
	if cfg.Bucket == "" || cfg.AccessKey == "" || cfg.SecretKey == "" {
		return nil, errors.New("a bucket, an access key and a secret key are needed")
	}
	if cfg.Prefix != "" && (strings.HasPrefix(cfg.Prefix, "/") || !strings.HasSuffix(cfg.Prefix, "/") || strings.Contains(cfg.Prefix, "//")) {
		return nil, errors.New("the prefix must end with a slash and not start with one, such as rubrel/")
	}
	return u, nil
}

func cmpDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// Ping checks that the bucket answers. The error says what failed, not the keys.
func (s *Store) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()
	ok, err := s.client.BucketExists(ctx, s.bucket)
	switch {
	case err != nil:
		return fmt.Errorf("bucket %s: %s", s.bucket, describe(err))
	case !ok:
		return fmt.Errorf("bucket %s does not exist: create it first", s.bucket)
	}
	return nil
}

// describe tells an error of the service by its code, and any other by its text: a refusal of the
// credentials is "AccessDenied", never the key.
func describe(err error) string {
	if r := minio.ToErrorResponse(err); r.Code != "" {
		return r.Code + ": " + r.Message
	}
	return err.Error()
}

func (s *Store) name(key string) string { return s.prefix + key }

// Put stores the content r yields under key. The size is read from the reader when it is known; a part is
// held in memory at a time.
func (s *Store) Put(ctx context.Context, key string, r io.Reader) error {
	if err := media.CheckKey(key); err != nil {
		return err
	}
	_, err := s.client.PutObject(ctx, s.bucket, s.name(key), r, sizeOf(r), minio.PutObjectOptions{
		PartSize: partSize, NumThreads: 1, ContentType: "application/octet-stream",
	})
	if err != nil {
		return fmt.Errorf("store %s: %s", key, describe(err))
	}
	return nil
}

// sizeOf returns what a reader says it holds, or -1: the service then takes it in parts.
func sizeOf(r io.Reader) int64 {
	switch v := r.(type) {
	case *bytes.Reader:
		return int64(v.Len())
	case *strings.Reader:
		return int64(v.Len())
	case *os.File:
		if info, err := v.Stat(); err == nil && info.Mode().IsRegular() {
			return info.Size()
		}
	}
	return -1
}

// Open returns the object, which reads and seeks with range requests: a video is served in ranges without
// the whole file passing through the server. A missing key is media.ErrNotFound.
func (s *Store) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := media.CheckKey(key); err != nil {
		return nil, err
	}
	object, err := s.client.GetObject(ctx, s.bucket, s.name(key), minio.GetObjectOptions{})
	if err == nil {
		_, err = object.Stat() // GetObject is lazy: this is where a missing key shows
	}
	if err != nil {
		if object != nil {
			_ = object.Close()
		}
		if code := minio.ToErrorResponse(err).Code; code == minio.NoSuchKey || code == "NotFound" {
			return nil, media.ErrNotFound
		}
		return nil, fmt.Errorf("open %s: %s", key, describe(err))
	}
	return object, nil
}

// Delete removes the object; a missing key is not an error.
func (s *Store) Delete(ctx context.Context, key string) error {
	if err := media.CheckKey(key); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()
	if err := s.client.RemoveObject(ctx, s.bucket, s.name(key), minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("delete %s: %s", key, describe(err))
	}
	return nil
}

// DeleteAll removes every object under the prefix, which has the shape of a key.
func (s *Store) DeleteAll(ctx context.Context, prefix string) error {
	if err := media.CheckKey(prefix); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()
	names := make(chan minio.ObjectInfo)
	var listErr error
	go func() {
		defer close(names)
		for o := range s.client.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: s.name(prefix) + "/", Recursive: true}) {
			if o.Err != nil {
				listErr = o.Err
				return
			}
			names <- o
		}
	}()
	var failures []error
	for r := range s.client.RemoveObjects(ctx, s.bucket, names, minio.RemoveObjectsOptions{}) {
		failures = append(failures, r.Err)
	}
	if listErr != nil {
		failures = append(failures, listErr)
	}
	if err := errors.Join(failures...); err != nil {
		return fmt.Errorf("delete %s: %s", prefix, describe(err))
	}
	return nil
}
