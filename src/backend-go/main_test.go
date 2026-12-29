package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/alicebob/miniredis/v2/server"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/migrations"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/worker"
)

// These tests run the real commands on a mocked PostgreSQL (dbtest), an
// in-memory Redis and a small S3, and stop them with a signal, as Compose
// does.

type (
	step = dbtest.Step
	row  = dbtest.Row
	env  = map[string]string
)

const secret = "0123456789abcdef0123456789abcdef"

// logs collects what is logged.
type logs struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// wait fails the test unless want is logged; the pipe is read a moment later.
func (l *logs) wait(t *testing.T, want string) {
	t.Helper()
	for range 200 {
		if strings.Contains(l.String(), want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("logged %s\nwant %q", l, want)
}

// capture collects the test's logs: os.Stderr is a pipe, since a command
// sets up its own logger on it.
func capture(t *testing.T) *logs {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	out, copied := &logs{}, make(chan struct{})
	go func() { defer close(copied); _, _ = io.Copy(out, r) }()
	stderr, logger, level := os.Stderr, log.Logger, zerolog.GlobalLevel()
	os.Stderr, log.Logger = w, zerolog.New(w)
	t.Cleanup(func() {
		os.Stderr, log.Logger = stderr, logger
		zerolog.SetGlobalLevel(level)
		_ = w.Close()
		<-copied
	})
	return out
}

// bucket is an S3 where every bucket exists, or none may be read.
func bucket(t *testing.T, status int) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "http://")
}

// freePort is a port nobody listens on; takenPort is one somebody does.
func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return port
}

func takenPort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return port
}

// setup is a working environment on these database answers, changed by
// over. The working directory is an empty one, so no .env.be is read.
func setup(t *testing.T, steps []step, over env) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	vars := env{
		"ENVIRONMENT": "development", "HOST": "127.0.0.1", "PORT": freePort(t), "LOG_LEVEL": "INFO", "SETUP_CODE": "",
		"DATABASE_URL": dbtest.Server(t, steps...), "SECRET_KEY": secret, "CORS_ORIGINS": `["http://localhost:3000"]`,
		"ENCRYPTION_KEY": base64.StdEncoding.EncodeToString([]byte(secret)),
		"REDIS_URL":      "redis://" + miniredis.RunT(t).Addr() + "/0",
		"S3_ENDPOINT":    bucket(t, http.StatusOK), "S3_BUCKET": "files", "S3_REGION": "us-east-1", "S3_USE_SSL": "false",
		"MINIO_ROOT_USER": "u", "MINIO_ROOT_PASSWORD": "p",
		"SCHEDULER_PAUSED_JOBS": "", "SCHEDULER_CRON_OVERRIDES": "", "LLM_INTERNAL_HOSTS": "127.0.0.1",
		// No provider: nothing here may reach a real one.
		"DEFAULT_LLM_PROVIDER": "custom", "CUSTOM_LLM_API_KEY": "", "CUSTOM_LLM_BASE_URL": "",
		"OPENAI_API_KEY": "", "OPENROUTER_API_KEY": "", "GEMINI_API_KEY": "", "ANTHROPIC_API_KEY": "",
	}
	for k, v := range over {
		vars[k] = v
	}
	for k, v := range vars {
		t.Setenv(k, v)
	}
}

// config is the configuration of setup.
func config(t *testing.T) *utils.Config {
	t.Helper()
	cfg, err := utils.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// command runs `backend-go args...` until it ends. Once ready answers
// true, or at once when it is nil, it is told to stop, until it does.
func command(t *testing.T, stop bool, ready func() bool, args ...string) error {
	t.Helper()
	old := os.Args
	os.Args = append([]string{"backend-go"}, args...)
	defer func() { os.Args = old }()
	// A signal the command does not listen to yet must not end the tests.
	guard := make(chan os.Signal, 1)
	signal.Notify(guard, syscall.SIGTERM)
	defer signal.Stop(guard)

	done := make(chan error, 1)
	go func() { done <- run() }()
	deadline := time.After(30 * time.Second)
	for {
		select {
		case err := <-done:
			return err
		case <-deadline:
			t.Fatal("the command did not end")
		case <-time.After(20 * time.Millisecond):
			if stop && (ready == nil || ready()) {
				ready = nil
				if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func get(path string) (int, string) {
	resp, err := http.Get("http://127.0.0.1:" + os.Getenv("PORT") + path)
	if err != nil {
		return 0, ""
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

var schema = dbtest.Q(`SELECT version_id FROM goose_db_version ORDER BY id DESC LIMIT 1`, row{"version_id": migrations.Latest()})

// Each command's way to start, or the reason it gives for not starting.
func TestCommands(t *testing.T) {
	closed := "redis://127.0.0.1:1/0"
	goose := func(versions ...int64) []step {
		rows := []row{}
		for _, v := range versions {
			rows = append([]row{{"a_version_id": v, "b_is_applied": true}}, rows...)
		}
		return []step{dbtest.Q(`SELECT EXISTS ( SELECT 1 FROM pg_tables`, row{"exists": true}),
			dbtest.Q(`SELECT version_id, is_applied from goose_db_version`, rows...),
			dbtest.Q(`SELECT max(version_id) FROM goose_db_version`, row{"max": migrations.Latest()})}
	}
	state := func(goose, alembic bool, tables int) step {
		return dbtest.Q(`SELECT to_regclass('public.goose_db_version') IS NOT NULL`, row{"a_goose": goose, "b_alembic": alembic, "c_tables": tables})
	}
	healthy := func() bool { code, _ := get("/api/v1/health/ready"); return code == http.StatusOK }
	ok := []step{schema}
	cases := []struct {
		name  string
		args  []string
		steps []step
		env   env
		stop  bool
		ready func() bool
		err   string // "": it ends without one
		log   string
	}{
		{name: "no configuration", env: env{"SECRET_KEY": ""}, err: "SECRET_KEY must be"},
		{name: "unknown command", args: []string{"serve"}, err: `unknown command "serve"`},

		{name: "migrate: a database of the Alembic days", args: []string{"migrate"},
			steps: append([]step{state(false, true, 30), dbtest.Q(`SELECT version_num FROM public.alembic_version`, row{"version_num": migrations.AlembicHead}),
				dbtest.X("DO $", 0).Notice("two ID numbers changed")}, goose(0, 1)...), log: "two ID numbers changed"},
		{name: "migrate: up to date, in production", args: []string{"migrate"}, env: env{"ENVIRONMENT": "production"},
			steps: append([]step{state(true, false, 30)}, goose(0, 1, 2, 3, 4, 5)...), log: `"message":"schema is up to date"`},
		{name: "migrate: another program's tables", args: []string{"migrate"}, steps: []step{state(false, false, 2)}, err: "migrate: "},
		{name: "migrate: no database is named", args: []string{"migrate"}, env: env{"DATABASE_URL": ""}, err: "DATABASE_URL is not set"},
		{name: "migrate: not a URL", args: []string{"migrate"}, env: env{"DATABASE_URL": "postgres://%zz"}, err: "DATABASE_URL"},
		{name: "migrate: a URL that is no PostgreSQL's", args: []string{"migrate"}, env: env{"DATABASE_URL": "postgres://u:p@h/db?sslmode=maybe"}, err: "sslmode"},

		{name: "api: no database", env: env{"DATABASE_URL": "postgres://u:p@127.0.0.1:1/db?sslmode=disable"}, err: "127.0.0.1"},
		{name: "api: no schema", err: "run `backend-go migrate` first"},
		{name: "api: not a Redis URL", steps: ok, env: env{"REDIS_URL": "x"}, err: "REDIS_URL"},
		{name: "api: no storage", steps: ok, env: env{"S3_ENDPOINT": bucket(t, http.StatusForbidden)}, err: "storage: cannot reach"},
		{name: "api: the port is taken", args: []string{"api"}, steps: ok, env: env{"PORT": takenPort(t)}, err: "address already in use"},
		{name: "api: an older schema is served", stop: true, ready: healthy, log: "database schema revision differs",
			steps: []step{dbtest.Q(`SELECT version_id FROM goose_db_version ORDER BY id DESC LIMIT 1`, row{"version_id": int64(1)})}},

		{name: "worker: no database", args: []string{"worker"}, err: "run `backend-go migrate` first"},
		{name: "worker: no storage", args: []string{"worker"}, steps: ok, env: env{"S3_ENDPOINT": bucket(t, http.StatusForbidden)}, err: "storage: cannot reach"},
		{name: "worker: not a Redis URL", args: []string{"worker"}, steps: ok, env: env{"REDIS_URL": "x"}, err: "REDIS_URL"},
		{name: "worker: runs until it is told to stop", args: []string{"worker"}, steps: ok, stop: true, ready: healthy, log: "worker stopped"},
		{name: "worker: the probe's port is taken", args: []string{"worker"}, steps: ok, env: env{"PORT": takenPort(t)}, stop: true,
			ready: func() bool { time.Sleep(300 * time.Millisecond); return true }, log: "probe server stopped"},

		{name: "scheduler: an override that is no name=spec", args: []string{"scheduler"}, env: env{"SCHEDULER_CRON_OVERRIDES": "x"}, err: "is not name=spec"},
		{name: "scheduler: no database", args: []string{"scheduler"}, err: "run `backend-go migrate` first"},
		{name: "scheduler: stopped while it waits for Redis", args: []string{"scheduler"}, steps: ok, env: env{"REDIS_URL": closed}, stop: true, err: "context canceled"},
		{name: "scheduler: an override of no job", args: []string{"scheduler"}, steps: ok, env: env{"SCHEDULER_CRON_OVERRIDES": "nap=* * * * *"}, err: "nap"},
		{name: "scheduler: no such paused job", args: []string{"scheduler"}, steps: ok, env: env{"SCHEDULER_PAUSED_JOBS": "nap"}, err: `no job named "nap"`},
		{name: "scheduler: runs until it is told to stop", args: []string{"scheduler"}, steps: ok, stop: true, ready: healthy, log: "scheduler.job"},

		{name: "ping: not a Redis URL", args: []string{"ping"}, env: env{"REDIS_URL": "x"}, err: "REDIS_URL"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := capture(t)
			setup(t, c.steps, c.env)
			err := command(t, c.stop, c.ready, c.args...)
			if (err == nil) != (c.err == "") || (err != nil && !strings.Contains(err.Error(), c.err)) {
				t.Fatalf("ended with %v, want %q\n%s", err, c.err, out)
			}
			out.wait(t, c.log)
		})
	}
}

// ping waits for a worker to run its task.
func TestPing(t *testing.T) {
	refuse := func(mr *miniredis.Miniredis) {
		mr.Server().SetPreHook(func(p *server.Peer, cmd string, _ ...string) bool {
			if cmd == "PING" || cmd == "HELLO" || cmd == "CLIENT" {
				return false
			}
			p.WriteError("ERR read-only")
			return true
		})
	}
	cases := []struct {
		name   string
		before func(*miniredis.Miniredis)
		worker bool
		err    string
		log    string
	}{
		{"a worker answers", nil, true, "", "ping completed by a worker"},
		{"no worker", nil, false, "(is the worker up?)", ""},
		{"the task cannot be queued", refuse, false, "read-only", ""},
	}
	wait := pingWait
	t.Cleanup(func() { pingWait = wait })
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := capture(t)
			mr := miniredis.RunT(t)
			setup(t, nil, env{"REDIS_URL": "redis://" + mr.Addr() + "/0"})
			pingWait = time.Second
			if c.worker {
				pingWait = 20 * time.Second
				rdb, err := queue.OpenRedis(os.Getenv("REDIS_URL"))
				if err != nil {
					t.Fatal(err)
				}
				defer rdb.Close()
				srv := worker.NewServer(rdb, worker.Config{Concurrency: 1, ShutdownTimeout: time.Second})
				if err := srv.Start(asynq.HandlerFunc(func(context.Context, *asynq.Task) error { return nil })); err != nil {
					t.Fatal(err)
				}
				defer srv.Shutdown()
			}
			if c.before != nil {
				c.before(mr)
			}
			err := command(t, false, nil, "ping")
			if (err == nil) != (c.err == "") || (err != nil && !strings.Contains(err.Error(), c.err)) {
				t.Fatalf("ended with %v, want %q", err, c.err)
			}
			out.wait(t, c.log)
		})
	}
}

// The running API answers through every part main wires: the probes, an
// admin's sign-in, the database and an AI provider.
func TestServedAPI(t *testing.T) {
	admin, conn := uuid.New(), uuid.New()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"object":"list","data":[{"id":"m","object":"model"}]}`)
	}))
	defer provider.Close()
	token, _ := utils.NewJWT(secret, time.Hour).CreateAccessToken(admin.String(), "a@x.id")
	now := time.Now().UTC()
	steps := []step{schema,
		dbtest.Q(`FROM "users" WHERE id = $1`, row{"id": admin.String(), "email": "a@x.id", "full_name": "Ani", "role": string(model.RoleAdmin), "status": string(model.StatusActive), "created_at": now}),
		dbtest.Q(`FROM "ai_connections" WHERE id = $1`, row{"id": conn.String(), "name": "Main", "type": llm.TypeCompatible, "base_url": provider.URL + "/v1", "status": model.ConnNotTested, "created_at": now}),
	}
	cases := []struct {
		name, method, path, token string
		status                    int
		text                      string
	}{
		{"root", http.MethodGet, "/", "", 200, "AI Learning Platform Backend"},
		{"ready", http.MethodGet, "/api/v1/health/ready", "", 200, `"redis":true`},
		{"no token", http.MethodGet, "/api/v1/admin/ai-connections", "", 401, "detail"},
		{"an AI provider is tested", http.MethodPost, "/api/v1/admin/ai-connections/" + conn.String() + "/test", token, 200, `"connected"`},
	}
	out := capture(t)
	mr := miniredis.RunT(t)
	setup(t, steps, env{"REDIS_URL": "redis://" + mr.Addr() + "/0"})
	tested := false
	err := command(t, true, func() bool {
		if code, _ := get("/api/v1/health/live"); code != http.StatusOK {
			return false
		}
		if tested {
			// The connection test's analytics event is queued on its own:
			// wait for it, so nothing of this server is left running.
			return mr.Exists("asynq:{" + queue.Low + "}:pending")
		}
		tested = true
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				req, err := http.NewRequest(c.method, "http://127.0.0.1:"+os.Getenv("PORT")+c.path, nil)
				if err != nil {
					t.Fatal(err)
				}
				if c.token != "" {
					req.Header.Set("Authorization", "Bearer "+c.token)
				}
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				b, _ := io.ReadAll(resp.Body)
				if resp.StatusCode != c.status || !strings.Contains(string(b), c.text) {
					t.Fatalf("answered %d %s, want %d with %q", resp.StatusCode, b, c.status, c.text)
				}
			})
		}
		return false
	}, "api")
	if err != nil || !tested {
		t.Fatalf("ended with %v, tested %v\n%s", err, tested, out)
	}
}

// Main ends the process with status 1 when the command fails.
func TestMainExit(t *testing.T) {
	cases := []struct {
		name, command string
		exits         bool
	}{
		{"it fails", "serve", true},
		{"it succeeds", "migrate", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := capture(t)
			setup(t, []step{
				dbtest.Q(`SELECT to_regclass('public.goose_db_version') IS NOT NULL`, row{"a_goose": true, "b_alembic": false, "c_tables": 30}),
				dbtest.Q(`SELECT EXISTS ( SELECT 1 FROM pg_tables`, row{"exists": true}),
				dbtest.Q(`SELECT version_id, is_applied from goose_db_version`, row{"a_version_id": migrations.Latest(), "b_is_applied": true}, row{"a_version_id": int64(4), "b_is_applied": true},
					row{"a_version_id": int64(3), "b_is_applied": true}, row{"a_version_id": int64(2), "b_is_applied": true}, row{"a_version_id": int64(1), "b_is_applied": true}, row{"a_version_id": int64(0), "b_is_applied": true}),
				dbtest.Q(`SELECT max(version_id) FROM goose_db_version`, row{"max": migrations.Latest()}),
			}, nil)
			exited := false
			zerolog.FatalExitFunc = func() { exited = true }
			args := os.Args
			os.Args = []string{"backend-go", c.command}
			defer func() { zerolog.FatalExitFunc, os.Args = nil, args }()
			main()
			if exited != c.exits {
				t.Fatalf("exited %v, want %v\n%s", exited, c.exits, out)
			}
		})
	}
}

// What a command does with a configuration LoadConfig would refuse.
func TestStartFailures(t *testing.T) {
	cases := []struct {
		name   string
		start  func(t *testing.T, cfg *utils.Config) error
		change func(*utils.Config)
		random bool // no random numbers
		want   string
	}{
		{"api: no encryption key", func(_ *testing.T, cfg *utils.Config) error { return runAPI(cfg) }, func(cfg *utils.Config) { cfg.EncryptionKey = nil }, false, "key"},
		{"worker: no encryption key", func(_ *testing.T, cfg *utils.Config) error { return runWorker(cfg) }, func(cfg *utils.Config) { cfg.EncryptionKey = nil }, false, "key"},
		{"api: no setup code", func(_ *testing.T, cfg *utils.Config) error { return runAPI(cfg) }, func(*utils.Config) {}, true, "no entropy"},
		{"database: closed", func(*testing.T, *utils.Config) error {
			return dbReady(&gorm.DB{Config: &gorm.Config{}})(context.Background())
		}, func(*utils.Config) {}, false, gorm.ErrInvalidDB.Error()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			capture(t)
			setup(t, []step{schema}, nil)
			cfg := config(t)
			c.change(cfg)
			if c.random {
				reader := rand.Reader
				rand.Reader = iotest.ErrReader(errors.New("no entropy"))
				defer func() { rand.Reader = reader }()
			}
			if err := c.start(t, cfg); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
		})
	}
}

// The log tells how to create the first admin, and never a code that was
// configured.
func TestAnnounceSetup(t *testing.T) {
	admins := dbtest.Q(`SELECT EXISTS (SELECT 1 FROM users WHERE role = $1`, row{"exists": true})
	cases := []struct {
		name, code string
		steps      []step
		want, not  string
	}{
		{"an admin exists", "", []step{admins}, "", "setup"},
		{"a generated code is logged", "", nil, `"setup_code":"`, "SETUP_CODE in"},
		{"a configured code is not", "ABCD-1234", nil, "enter SETUP_CODE", "ABCD-1234"},
		{"the database does not answer", "", []step{admins.Fails(dbtest.ErrDB)}, "setup.check_failed", "setup_code"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out bytes.Buffer
			logger := log.Logger
			log.Logger = zerolog.New(&out)
			defer func() { log.Logger = logger }()
			setup, err := service.NewSetupService(repository.NewUserRepository(dbtest.NewWorld(c.steps...).DB), c.code)
			if err != nil {
				t.Fatal(err)
			}
			announceSetup(setup)
			if !strings.Contains(out.String(), c.want) || strings.Contains(out.String(), c.not) {
				t.Fatalf("logged %q, want %q and not %q", out.String(), c.want, c.not)
			}
		})
	}
}

func TestSetupLogging(t *testing.T) {
	cases := []struct {
		name, environment, level string
		want                     zerolog.Level
		json                     bool
	}{
		{"a name zerolog does not have", "development", "WARNING", zerolog.InfoLevel, false},
		{"debug", "development", "DEBUG", zerolog.DebugLevel, false},
		{"no level", "production", "", zerolog.InfoLevel, true},
		{"error, in production", "production", "ERROR", zerolog.ErrorLevel, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := capture(t)
			setupLogging(&utils.Config{Environment: c.environment, LogLevel: c.level})
			if got := zerolog.GlobalLevel(); got != c.want {
				t.Fatalf("level %v, want %v", got, c.want)
			}
			log.Error().Msg("x")
			out.wait(t, "x")
			if got := strings.HasPrefix(out.String(), "{"); got != c.json {
				t.Fatalf("JSON %v, want %v: %s", got, c.json, out)
			}
		})
	}
}

// answer is an AI provider with one reply.
type answer struct {
	resp *llm.Response
	err  error
}

func (a answer) Generate(context.Context, []llm.Message, llm.Params) (*llm.Response, error) {
	return a.resp, a.err
}

func (a answer) OpenStream(context.Context, []llm.Message, llm.Params) (llm.Stream, error) {
	return nil, errors.New("not used")
}

func TestSummarizer(t *testing.T) {
	text, down := "They discussed motion.", errors.New("down")
	cases := []struct {
		name string
		by   answer
		want string
		err  string
	}{
		{"a summary", answer{resp: &llm.Response{Content: &text}}, text, ""},
		{"no text", answer{resp: &llm.Response{}}, "", "empty summary"},
		{"the provider fails", answer{err: down}, "", "down"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := summarizer(llm.NewServiceWithProvider(false, nil, c.by))(context.Background(), []llm.Message{{Role: "user", Content: "x"}})
			if got != c.want || (err == nil) != (c.err == "") || (err != nil && !strings.Contains(err.Error(), c.err)) {
				t.Fatalf("got %q, %v; want %q, %q", got, err, c.want, c.err)
			}
		})
	}
}
