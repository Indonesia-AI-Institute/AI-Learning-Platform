package storage

import (
	"bufio"
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"
)

// fakeS3 answers the few S3 calls the store makes, for one bucket.
// TestMinIORoundTrip proves the same calls on a real MinIO.
type fakeS3 struct {
	mu      sync.Mutex
	bucket  bool // it exists
	objects map[string]fakeObject
	// fail answers a call ("PUT /files/key") with this S3 error code.
	fail map[string]string
	// before runs ahead of each call.
	before func(f *fakeS3, call string)
}

type fakeObject struct {
	data []byte
	typ  string
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	call := r.Method + " " + strings.TrimSuffix(r.URL.Path, "/")
	if f.before != nil {
		f.before(f, call)
	}
	refuse := func(code string, status int) {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(status)
		if r.Method != http.MethodHead {
			fmt.Fprintf(w, "<Error><Code>%s</Code><Message>%s</Message></Error>", code, code)
		}
	}
	if code := f.fail[call]; code != "" {
		refuse(code, http.StatusForbidden)
		return
	}
	key := strings.TrimPrefix(r.URL.Path, "/files/")
	object := strings.HasPrefix(r.URL.Path, "/files/") && key != ""
	switch {
	case !object && r.Method == http.MethodPut:
		f.bucket = true
	case !f.bucket:
		refuse("NoSuchBucket", http.StatusNotFound)
	case !object: // HEAD of the bucket
	case r.Method == http.MethodDelete:
		delete(f.objects, key)
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPut && r.Header.Get("X-Amz-Copy-Source") != "":
		src, _ := url.PathUnescape(r.Header.Get("X-Amz-Copy-Source"))
		o, ok := f.objects[strings.TrimPrefix(strings.TrimPrefix(src, "/"), "files/")]
		if !ok {
			refuse("NoSuchKey", http.StatusNotFound)
			return
		}
		f.objects[key] = o
		fmt.Fprint(w, `<CopyObjectResult><ETag>"x"</ETag><LastModified>2026-12-07T09:00:00Z</LastModified></CopyObjectResult>`)
	case r.Method == http.MethodPut:
		f.objects[key] = fakeObject{unchunk(r), r.Header.Get("Content-Type")}
		w.Header().Set("ETag", `"x"`)
	default:
		o, ok := f.objects[key]
		if !ok {
			refuse("NoSuchKey", http.StatusNotFound)
			return
		}
		sum := md5.Sum(o.data)
		w.Header().Set("ETag", `"`+hex.EncodeToString(sum[:])+`"`)
		w.Header().Set("Content-Type", o.typ)
		http.ServeContent(w, r, "", time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC), bytes.NewReader(o.data))
	}
}

// unchunk reads a body signed in chunks: each is "size;chunk-signature=…".
func unchunk(r *http.Request) []byte {
	if !strings.HasPrefix(r.Header.Get("X-Amz-Content-Sha256"), "STREAMING-") {
		b, _ := io.ReadAll(r.Body)
		return b
	}
	var out []byte
	br := bufio.NewReader(r.Body)
	for {
		line, err := br.ReadString('\n')
		size, _, _ := strings.Cut(strings.TrimSpace(line), ";")
		n, perr := strconv.ParseInt(size, 16, 64)
		if err != nil || perr != nil || n == 0 {
			_, _ = io.Copy(io.Discard, br)
			return out
		}
		part := make([]byte, n)
		_, _ = io.ReadFull(br, part)
		out = append(out, part...)
		_, _ = br.ReadString('\n')
	}
}

func newFake(t *testing.T) (*fakeS3, Config) {
	t.Helper()
	f := &fakeS3{objects: map[string]fakeObject{}, fail: map[string]string{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, Config{Endpoint: strings.TrimPrefix(srv.URL, "http://"), AccessKey: "a", SecretKey: "secret-key", Bucket: "files", Region: "us-east-1"}
}

// The bucket is found or made at startup; a storage that cannot be reached
// stops it.
func TestNewMinIO(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(f *fakeS3, cfg *Config)
		want  string
	}{
		{"the bucket exists", func(f *fakeS3, _ *Config) { f.bucket = true }, ""},
		{"the bucket is made", func(*fakeS3, *Config) {}, ""},
		{"another instance made it meanwhile", func(f *fakeS3, _ *Config) {
			f.before = func(f *fakeS3, call string) {
				if call == "PUT /files" {
					f.bucket, f.fail[call] = true, "BucketAlreadyOwnedByYou"
				}
			}
		}, ""},
		{"the bucket cannot be made", func(f *fakeS3, _ *Config) { f.fail["PUT /files"] = "AccessDenied" }, `storage: cannot create bucket "files"`},
		{"the keys are refused", func(f *fakeS3, _ *Config) { f.fail["HEAD /files"] = "AccessDenied" }, "storage: cannot reach "},
		{"not an address", func(_ *fakeS3, cfg *Config) { cfg.Endpoint = "http://x/y" }, "storage: "},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, cfg := newFake(t)
			c.setup(f, &cfg)
			s, err := NewMinIO(context.Background(), cfg)
			if (err == nil) != (c.want == "") || err != nil && !strings.HasPrefix(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			if (s != nil) != (c.want == "") {
				t.Fatalf("store %v", s)
			}
		})
	}
}

// Both stores behave the same, so the tests that use Memory hold for the
// bucket.
func TestStores(t *testing.T) {
	ctx := context.Background()
	const body = "%PDF-1.4 hello"
	put := func(s Store, key string) error {
		return s.Put(ctx, key, strings.NewReader(body), int64(len(body)), "application/pdf")
	}
	read := func(s Store, key string) error {
		o, err := s.Get(ctx, key)
		if err != nil {
			return err
		}
		defer o.Body.Close()
		got, err := io.ReadAll(o.Body)
		if err != nil || string(got) != body || o.Size != int64(len(body)) || o.ContentType != "application/pdf" {
			return fmt.Errorf("read %q (%d, %s): %v", got, o.Size, o.ContentType, err)
		}
		return nil
	}
	stores := map[string]func(t *testing.T) Store{
		"memory": func(*testing.T) Store { return NewMemory() },
		"bucket": func(t *testing.T) Store {
			_, cfg := newFake(t)
			s, err := NewMinIO(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			return s
		},
	}
	for _, c := range []struct {
		name string
		do   func(s Store) error
		want error
	}{
		{"put, then get", func(s Store) error { return errors.Join(put(s, "m/1"), read(s, "m/1")) }, nil},
		{"get a missing object", func(s Store) error { return read(s, "m/1") }, ErrNotFound},
		{"a copy outlives its source (PRD p.36)", func(s Store) error {
			return errors.Join(put(s, "m/1"), s.Copy(ctx, "m/1", "m/2"), s.Delete(ctx, "m/1"), read(s, "m/2"))
		}, nil},
		{"copy a missing object", func(s Store) error { return s.Copy(ctx, "m/1", "m/2") }, ErrNotFound},
		{"a deleted object is gone", func(s Store) error { return errors.Join(put(s, "m/1"), s.Delete(ctx, "m/1"), read(s, "m/1")) }, ErrNotFound},
		{"delete a missing object", func(s Store) error { return s.Delete(ctx, "m/1") }, nil},
		{"ready", func(s Store) error { return s.Ready(ctx) }, nil},
	} {
		for name, open := range stores {
			t.Run(c.name+", "+name, func(t *testing.T) {
				if err := c.do(open(t)); !errors.Is(err, c.want) || (err == nil) != (c.want == nil) {
					t.Fatalf("got %v, want %v", err, c.want)
				}
			})
		}
	}
}

func TestBucketFailures(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name  string
		setup func(f *fakeS3)
		do    func(s Store) error
		want  string
	}{
		{"the bucket is gone", func(f *fakeS3) { f.bucket = false }, func(s Store) error { return s.Ready(ctx) }, `storage: bucket "files" is missing`},
		{"the keys are refused", func(f *fakeS3) { f.fail["HEAD /files"] = "AccessDenied" }, func(s Store) error { return s.Ready(ctx) }, "Access Denied"},
		{"an object without a name", func(*fakeS3) {}, func(s Store) error { _, err := s.Get(ctx, ""); return err }, "Object name cannot be empty"},
		{"a delete is refused", func(f *fakeS3) { f.fail["DELETE /files/m"] = "AccessDenied" }, func(s Store) error { return s.Delete(ctx, "m") }, "AccessDenied"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, cfg := newFake(t)
			s, err := NewMinIO(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			f.mu.Lock()
			c.setup(f)
			f.mu.Unlock()
			if err := c.do(s); err == nil || !strings.Contains(err.Error(), c.want) || errors.Is(err, ErrNotFound) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
		})
	}
}

// What only Memory has: failures a test asks for, and the list of keys.
func TestMemory(t *testing.T) {
	ctx := context.Background()
	refused := errors.New("bucket down")
	put := func(m *Memory, key string) error { return m.Put(ctx, key, strings.NewReader("x"), 1, "") }
	for _, c := range []struct {
		name string
		do   func(m *Memory) error
		want string
		keys []string
	}{
		{"keys are sorted", func(m *Memory) error { return errors.Join(put(m, "b"), put(m, "a")) }, "", []string{"a", "b"}},
		{"puts refused", func(m *Memory) error { m.FailPut = refused; return put(m, "a") }, "bucket down", []string{}},
		{"a reader that fails", func(m *Memory) error { return m.Put(ctx, "a", iotest.ErrReader(refused), 1, "") }, "bucket down", []string{}},
		{"another size than said", func(m *Memory) error { return m.Put(ctx, "a", strings.NewReader("xy"), 1, "") }, "storage: read 2 bytes, expected 1", []string{}},
		{"copies refused after the first", func(m *Memory) error {
			m.FailCopyAfter = 1
			if err := errors.Join(put(m, "a"), m.Copy(ctx, "a", "b")); err != nil {
				return err
			}
			return m.Copy(ctx, "a", "c")
		}, "storage: copy refused (test)", []string{"a", "b"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := NewMemory()
			err := c.do(m)
			if (err == nil) != (c.want == "") || err != nil && err.Error() != c.want {
				t.Fatalf("got %v, want %q", err, c.want)
			}
			if got := m.Keys(); !slices.Equal(got, c.keys) {
				t.Fatalf("keys %q, want %q", got, c.keys)
			}
		})
	}
}
