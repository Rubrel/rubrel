package s3test_test

import (
	"testing"

	"github.com/rubrel/rubrel/core/media/s3store"
	"github.com/rubrel/rubrel/core/media/s3store/s3test"
)

func TestEachTestGetsABucketOfItsOwn(t *testing.T) {
	a, b := s3test.Config(t), s3test.Config(t)
	if a.Bucket == b.Bucket {
		t.Fatal("two tests share a bucket")
	}
	if _, err := s3store.New(t.Context(), a); err != nil {
		t.Fatal(err)
	}
}
