package utils

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// The repo-root .env.be (see .env.be.example) builds DATABASE_URL from
// ${POSTGRES_*} references and has inline comments; it must load the way
// python-dotenv loads it for the Python backend.
func TestLoadConfigFromRepoEnvFile(t *testing.T) {
	keys := append([]string{"POSTGRES_USER", "POSTGRES_PASSWORD", "POSTGRES_HOST", "POSTGRES_PORT", "POSTGRES_DB"}, envKeys...)
	for _, k := range keys {
		t.Setenv(k, "") // restored after the test
		os.Unsetenv(k)
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := `POSTGRES_USER=app
POSTGRES_PASSWORD=pw
POSTGRES_DB=ai_learning
POSTGRES_PORT=5432
POSTGRES_HOST=db # service name of the database container
DATABASE_URL=postgresql+asyncpg://${POSTGRES_USER}:${POSTGRES_PASSWORD}@${POSTGRES_HOST}:${POSTGRES_PORT}/${POSTGRES_DB}
SECRET_KEY=0123456789abcdef0123456789abcdef
CORS_ORIGINS=["http://localhost:3000"]
DEFAULT_LLM_PROVIDER=OpenRouter
ENABLE_BANLIST_FILTER=false
S3_ENDPOINT=minio:9000
MINIO_ROOT_USER=ailearning
MINIO_ROOT_PASSWORD=change-me-too # inline comment
REDIS_URL=redis://:pw@redis:6379/0
`
	if err := os.WriteFile(filepath.Join(root, ".env.be"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "src", "backend-go")
	os.MkdirAll(sub, 0o755)
	t.Chdir(sub)

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DatabaseURL != "postgresql+asyncpg://app:pw@db:5432/ai_learning" {
		t.Errorf("DATABASE_URL = %q", cfg.DatabaseURL)
	}
	if cfg.LLMProvider != "openrouter" || cfg.EnableBanlistFilter || cfg.Port != "8000" ||
		!reflect.DeepEqual(cfg.CORSOrigins, []string{"http://localhost:3000"}) ||
		!reflect.DeepEqual(cfg.BannedKeywords, []string{"illegal", "exploit", "bypass"}) {
		t.Errorf("config: %+v", cfg)
	}
	if cfg.S3Endpoint != "minio:9000" || cfg.S3AccessKey != "ailearning" || cfg.S3SecretKey != "change-me-too" ||
		cfg.S3Bucket != "ailearning" || cfg.S3Region != "us-east-1" || cfg.S3UseSSL {
		t.Errorf("storage config: %+v", cfg)
	}
	if cfg.RedisURL != "redis://:pw@redis:6379/0" || cfg.WorkerConcurrency != 10 ||
		cfg.SchoolLocation.String() != "Asia/Jakarta" || cfg.SchedulerPausedJobs != nil {
		t.Errorf("queue config: %+v", cfg)
	}
}

func TestLoadConfigRequiresSecretAndCORS(t *testing.T) {
	for _, k := range envKeys {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Chdir(t.TempDir())
	t.Setenv("DATABASE_URL", "postgresql://x")
	t.Setenv("SECRET_KEY", "short")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("a short SECRET_KEY and no CORS_ORIGINS must fail")
	}
}

// File storage has no usable default (D-010), and S3_USE_SSL is read in
// both states (Critical Rule 6).
func TestLoadConfigStorage(t *testing.T) {
	base := func() {
		for _, k := range envKeys {
			t.Setenv(k, "")
			os.Unsetenv(k)
		}
		t.Chdir(t.TempDir())
		t.Setenv("DATABASE_URL", "postgresql://x")
		t.Setenv("SECRET_KEY", "0123456789abcdef0123456789abcdef")
		t.Setenv("CORS_ORIGINS", `["http://localhost:3000"]`)
		t.Setenv("REDIS_URL", "redis://redis:6379/0")
	}
	base()
	if _, err := LoadConfig(); err == nil || !strings.Contains(err.Error(), "S3_ENDPOINT") {
		t.Fatalf("no storage settings: err = %v, want one naming S3_ENDPOINT", err)
	}
	for _, ssl := range []bool{true, false} {
		base()
		t.Setenv("S3_ENDPOINT", "s3.example.org")
		t.Setenv("MINIO_ROOT_USER", "u")
		t.Setenv("MINIO_ROOT_PASSWORD", "p")
		t.Setenv("S3_BUCKET", "files")
		t.Setenv("S3_USE_SSL", strconv.FormatBool(ssl))
		cfg, err := LoadConfig()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.S3UseSSL != ssl || cfg.S3Bucket != "files" {
			t.Errorf("S3_USE_SSL=%v: %+v", ssl, cfg)
		}
	}
}

// DEFAULT_LLM_MULTIMODAL is off unless set, and read in both states
// (Critical Rule 6).
func TestLoadConfigMultimodal(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  bool
	}{{"", false}, {"true", true}, {"false", false}} {
		for _, k := range envKeys {
			t.Setenv(k, "")
			os.Unsetenv(k)
		}
		t.Chdir(t.TempDir())
		t.Setenv("DATABASE_URL", "postgresql://x")
		t.Setenv("SECRET_KEY", "0123456789abcdef0123456789abcdef")
		t.Setenv("CORS_ORIGINS", `["http://localhost:3000"]`)
		t.Setenv("S3_ENDPOINT", "minio:9000")
		t.Setenv("MINIO_ROOT_USER", "u")
		t.Setenv("MINIO_ROOT_PASSWORD", "p")
		t.Setenv("REDIS_URL", "redis://redis:6379/0")
		if tc.value != "" {
			t.Setenv("DEFAULT_LLM_MULTIMODAL", tc.value)
		}
		cfg, err := LoadConfig()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.LLMMultimodal != tc.want {
			t.Errorf("DEFAULT_LLM_MULTIMODAL=%q: got %v", tc.value, cfg.LLMMultimodal)
		}
	}
}

// The queue settings (D-016): REDIS_URL is required, the rest have
// defaults and are checked.
func TestLoadConfigQueue(t *testing.T) {
	jakarta := "Asia/Jakarta"
	for _, tc := range []struct {
		name        string
		env         map[string]string
		wantErr     string // a variable the error names
		concurrency int
		zone        string
		paused      []string
		overrides   string
	}{
		{"no REDIS_URL", map[string]string{}, "REDIS_URL", 0, "", nil, ""},
		{"defaults", map[string]string{"REDIS_URL": "redis://redis:6379/0"}, "", 10, jakarta, nil, ""},
		{"all set", map[string]string{
			"REDIS_URL": "redis://redis:6379/0", "WORKER_CONCURRENCY": "4", "SCHOOL_TIMEZONE": "Asia/Makassar",
			"SCHEDULER_PAUSED_JOBS": " ended_task_check , task_image_sweep ", "SCHEDULER_CRON_OVERRIDES": "ended_task_check=@every 1m",
		}, "", 4, "Asia/Makassar", []string{"ended_task_check", "task_image_sweep"}, "ended_task_check=@every 1m"},
		{"zero workers", map[string]string{"REDIS_URL": "redis://redis:6379/0", "WORKER_CONCURRENCY": "0"},
			"WORKER_CONCURRENCY", 0, "", nil, ""},
		{"workers not a number", map[string]string{"REDIS_URL": "redis://redis:6379/0", "WORKER_CONCURRENCY": "ten"},
			"WORKER_CONCURRENCY", 0, "", nil, ""},
		{"unknown zone", map[string]string{"REDIS_URL": "redis://redis:6379/0", "SCHOOL_TIMEZONE": "Mars/Base"},
			"SCHOOL_TIMEZONE", 0, "", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, k := range envKeys {
				t.Setenv(k, "")
				os.Unsetenv(k)
			}
			t.Chdir(t.TempDir())
			t.Setenv("DATABASE_URL", "postgresql://x")
			t.Setenv("SECRET_KEY", "0123456789abcdef0123456789abcdef")
			t.Setenv("CORS_ORIGINS", `["http://localhost:3000"]`)
			t.Setenv("S3_ENDPOINT", "minio:9000")
			t.Setenv("MINIO_ROOT_USER", "u")
			t.Setenv("MINIO_ROOT_PASSWORD", "p")
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cfg, err := LoadConfig()
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want one naming %s", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if cfg.WorkerConcurrency != tc.concurrency || cfg.SchoolLocation.String() != tc.zone ||
				!reflect.DeepEqual(cfg.SchedulerPausedJobs, tc.paused) || cfg.SchedulerCronOverrides != tc.overrides {
				t.Errorf("queue config: %+v", cfg)
			}
		})
	}
}
