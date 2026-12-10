package queue

import (
	"context"
	"os"
	"testing"

	"github.com/redis/go-redis/v9"
)

// Redis database numbers the real-Redis tests use, one per package: go
// test runs packages in parallel, and each test empties its database.
const (
	TestDBWorker    = 1
	TestDBScheduler = 2
)

// TestRedis is database db of the throwaway Redis named by REDIS_TEST_URL,
// emptied for the test, or a skip when it is not set (CI's Redis job sets
// it). Never point REDIS_TEST_URL at a Redis whose data matters.
func TestRedis(t testing.TB, db int) redis.UniversalClient {
	t.Helper()
	url := os.Getenv("REDIS_TEST_URL")
	if url == "" {
		t.Skip("REDIS_TEST_URL not set: needs a throwaway Redis")
	}
	opt, err := redis.ParseURL(url)
	if err != nil {
		t.Fatal(err)
	}
	opt.DB = db
	rdb := redis.NewClient(opt)
	if err := rdb.FlushDB(context.Background()).Err(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rdb.Close() })
	return rdb
}
