package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"testing"
	"time"
)

// TestMinIORoundTrip runs against a real MinIO, and is skipped unless
// S3_TEST_ENDPOINT is set (CI's integration job starts one):
//
//	docker run -d -p 9100:9000 -e MINIO_ROOT_USER=test -e MINIO_ROOT_PASSWORD=testtest minio/minio server /data
//	S3_TEST_ENDPOINT=localhost:9100 S3_TEST_ACCESS_KEY=test S3_TEST_SECRET_KEY=testtest go test ./repository/storage/
func TestMinIORoundTrip(t *testing.T) {
	endpoint := os.Getenv("S3_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("S3_TEST_ENDPOINT not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	bucket := fmt.Sprintf("test-%d", time.Now().UnixNano())
	s, err := NewMinIO(ctx, Config{
		Endpoint: endpoint, AccessKey: os.Getenv("S3_TEST_ACCESS_KEY"), SecretKey: os.Getenv("S3_TEST_SECRET_KEY"),
		Bucket: bucket, Region: "us-east-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Ready(ctx); err != nil {
		t.Fatalf("Ready: %v", err)
	}
	// A second connect finds the bucket instead of failing to create it.
	if _, err := NewMinIO(ctx, Config{Endpoint: endpoint, AccessKey: os.Getenv("S3_TEST_ACCESS_KEY"),
		SecretKey: os.Getenv("S3_TEST_SECRET_KEY"), Bucket: bucket, Region: "us-east-1"}); err != nil {
		t.Fatalf("reconnect: %v", err)
	}

	body := []byte("%PDF-1.4 hello")
	if err := s.Put(ctx, "materials/c/m", bytes.NewReader(body), int64(len(body)), "application/pdf"); err != nil {
		t.Fatal(err)
	}
	obj, err := s.Get(ctx, "materials/c/m")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(obj.Body)
	obj.Body.Close()
	if !bytes.Equal(got, body) || obj.Size != int64(len(body)) || obj.ContentType != "application/pdf" {
		t.Fatalf("got %q size %d type %q", got, obj.Size, obj.ContentType)
	}

	// A copy is its own object: it outlives the source (PRD p.36).
	if err := s.Copy(ctx, "materials/c/m", "materials/d/m"); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if err := s.Copy(ctx, "materials/c/missing", "materials/d/x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Copy of a missing object: %v, want ErrNotFound", err)
	}

	if err := s.Delete(ctx, "materials/c/m"); err != nil {
		t.Fatal(err)
	}
	copied, err := s.Get(ctx, "materials/d/m")
	if err != nil {
		t.Fatalf("copy after the source was deleted: %v", err)
	}
	got, _ = io.ReadAll(copied.Body)
	copied.Body.Close()
	if !bytes.Equal(got, body) || copied.ContentType != "application/pdf" {
		t.Fatalf("copy: got %q type %q", got, copied.ContentType)
	}
	if _, err := s.Get(ctx, "materials/c/m"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v, want ErrNotFound", err)
	}
	if err := s.Delete(ctx, "materials/c/m"); err != nil {
		t.Fatalf("deleting a missing object: %v", err)
	}
}
