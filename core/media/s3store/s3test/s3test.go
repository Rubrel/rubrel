// Package s3test gives integration tests a bucket on a real S3-compatible server (MinIO in CI).
package s3test

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/rubrel/rubrel/core/media/s3store"
)

// The environment of the test server.
const (
	EndpointEnv  = "RUBREL_TEST_S3_ENDPOINT"
	AccessKeyEnv = "RUBREL_TEST_S3_ACCESS_KEY"
	SecretKeyEnv = "RUBREL_TEST_S3_SECRET_KEY" //nolint:gosec // the name of a variable, not a secret // nosemgrep: hardcoded-secret
)

// Config returns the configuration of a bucket made for this test and emptied and removed at its end.
// Without a server the test is skipped, except in CI, where a skipped integration test would let the gate
// pass silently.
func Config(t testing.TB) s3store.Config {
	t.Helper()
	cfg := s3store.Config{Endpoint: os.Getenv(EndpointEnv), AccessKey: os.Getenv(AccessKeyEnv), SecretKey: os.Getenv(SecretKeyEnv)}
	if cfg.Endpoint == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s must be set in CI so that the S3 integration tests run", EndpointEnv)
		}
		t.Skipf("%s is not set: skipping the S3 integration test", EndpointEnv)
	}
	u, err := url.Parse(cfg.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := minio.New(u.Host, &minio.Options{Creds: credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""), Secure: u.Scheme == "https"})
	if err != nil {
		t.Fatal(err)
	}
	cfg.Bucket = "rubrel-test-" + strings.ToLower(rand.Text())[:16]
	if err := admin.MakeBucket(t.Context(), cfg.Bucket, minio.MakeBucketOptions{}); err != nil {
		t.Fatalf("make the test bucket: %v", err)
	}
	t.Cleanup(func() {
		ctx := context.Background() // t.Context() is canceled in cleanups
		for o := range admin.ListObjects(ctx, cfg.Bucket, minio.ListObjectsOptions{Recursive: true}) {
			_ = admin.RemoveObject(ctx, cfg.Bucket, o.Key, minio.RemoveObjectOptions{})
		}
		_ = admin.RemoveBucket(ctx, cfg.Bucket)
	})
	return cfg
}
