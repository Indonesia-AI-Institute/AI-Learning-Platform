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
ENCRYPTION_KEY=MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=
LLM_INTERNAL_HOSTS=vLLM.internal, localhost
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
	cases := []struct {
		name      string
		got, want any
	}{
		{"DATABASE_URL from ${POSTGRES_*}, comment dropped", cfg.DatabaseURL, "postgresql+asyncpg://app:pw@db:5432/ai_learning"},
		{"provider lower-cased", cfg.LLMProvider, "openrouter"},
		{"banlist filter off", cfg.EnableBanlistFilter, false},
		{"default port", cfg.Port, "8000"},
		{"CORS origins", cfg.CORSOrigins, []string{"http://localhost:3000"}},
		{"default banned keywords", cfg.BannedKeywords, []string{"illegal", "exploit", "bypass"}},
		{"S3 endpoint", cfg.S3Endpoint, "minio:9000"},
		{"S3 access key", cfg.S3AccessKey, "ailearning"},
		{"S3 secret, inline comment dropped", cfg.S3SecretKey, "change-me-too"},
		{"default bucket", cfg.S3Bucket, "ailearning"},
		{"default region", cfg.S3Region, "us-east-1"},
		{"SSL off by default", cfg.S3UseSSL, false},
		{"Redis URL", cfg.RedisURL, "redis://:pw@redis:6379/0"},
		{"default worker concurrency", cfg.WorkerConcurrency, 10},
		{"default school time zone", cfg.SchoolLocation.String(), "Asia/Jakarta"},
		{"no paused jobs", cfg.SchedulerPausedJobs, []string(nil)},
		{"encryption key decoded", string(cfg.EncryptionKey), "0123456789abcdef0123456789abcdef"},
		{"internal hosts lower-cased", cfg.LLMInternalHosts, []string{"vllm.internal", "localhost"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if !reflect.DeepEqual(c.got, c.want) {
				t.Fatalf("got %#v, want %#v", c.got, c.want)
			}
		})
	}
}

// baseEnv clears every setting and sets the required ones, then env.
func baseEnv(t *testing.T, env map[string]string) {
	t.Helper()
	for _, k := range envKeys {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Chdir(t.TempDir())
	for k, v := range map[string]string{
		"DATABASE_URL": "postgresql://x", "SECRET_KEY": "0123456789abcdef0123456789abcdef",
		"ENCRYPTION_KEY": "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=",
		"CORS_ORIGINS":   `["http://localhost:3000"]`, "S3_ENDPOINT": "minio:9000",
		"MINIO_ROOT_USER": "u", "MINIO_ROOT_PASSWORD": "p", "REDIS_URL": "redis://redis:6379/0",
	} {
		t.Setenv(k, v)
	}
	for k, v := range env {
		if v == "-" {
			os.Unsetenv(k)
			continue
		}
		t.Setenv(k, v)
	}
}

// Required settings: a strong SECRET_KEY, CORS_ORIGINS, and file storage,
// which has no usable default (D-010).
func TestLoadConfigRequired(t *testing.T) {
	cases := []struct {
		name    string
		env     map[string]string // "-" unsets
		wantErr string            // "" when any error will do
	}{
		{"short secret and no CORS", map[string]string{"SECRET_KEY": "short", "CORS_ORIGINS": "-"}, ""},
		{"no storage settings", map[string]string{"S3_ENDPOINT": "-", "MINIO_ROOT_USER": "-", "MINIO_ROOT_PASSWORD": "-"}, "S3_ENDPOINT"},
		{"no encryption key", map[string]string{"ENCRYPTION_KEY": "-"}, "ENCRYPTION_KEY"},
		{"encryption key not base64", map[string]string{"ENCRYPTION_KEY": "not base64!"}, "ENCRYPTION_KEY"},
		{"encryption key too short", map[string]string{"ENCRYPTION_KEY": "c2hvcnQ="}, "ENCRYPTION_KEY"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			baseEnv(t, c.env)
			_, err := LoadConfig()
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want one naming %q", err, c.wantErr)
			}
		})
	}
}

// Toggles are read in both states (Critical Rule 6): S3_USE_SSL, and
// DEFAULT_LLM_MULTIMODAL, which is off unless set.
func TestLoadConfigToggles(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		got  func(*Config) bool
		want bool
	}{
		{"S3_USE_SSL true", map[string]string{"S3_USE_SSL": strconv.FormatBool(true)}, func(c *Config) bool { return c.S3UseSSL }, true},
		{"S3_USE_SSL false", map[string]string{"S3_USE_SSL": strconv.FormatBool(false)}, func(c *Config) bool { return c.S3UseSSL }, false},
		{"S3_BUCKET set", map[string]string{"S3_BUCKET": "files"}, func(c *Config) bool { return c.S3Bucket == "files" }, true},
		{"multimodal unset", nil, func(c *Config) bool { return c.LLMMultimodal }, false},
		{"multimodal true", map[string]string{"DEFAULT_LLM_MULTIMODAL": "true"}, func(c *Config) bool { return c.LLMMultimodal }, true},
		{"multimodal false", map[string]string{"DEFAULT_LLM_MULTIMODAL": "false"}, func(c *Config) bool { return c.LLMMultimodal }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			baseEnv(t, c.env)
			cfg, err := LoadConfig()
			if err != nil {
				t.Fatal(err)
			}
			if got := c.got(cfg); got != c.want {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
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
			env := map[string]string{"REDIS_URL": "-"}
			for k, v := range tc.env {
				env[k] = v
			}
			baseEnv(t, env)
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

func TestLoadConfigInvalid(t *testing.T) {
	for _, c := range []struct{ name, key, value, want string }{
		{"no database", "DATABASE_URL", "-", "DATABASE_URL is required"},
		{"a toggle that is neither", "ENABLE_BANLIST_FILTER", "maybe", `ENABLE_BANLIST_FILTER: invalid boolean "maybe"`},
		{"a list that is not JSON", "BANNED_KEYWORDS", "illegal, exploit", "BANNED_KEYWORDS: must be a JSON array of strings"},
		{"a temperature that is no number", "DEFAULT_TEMPERATURE", "warm", "DEFAULT_TEMPERATURE: "},
	} {
		t.Run(c.name, func(t *testing.T) {
			baseEnv(t, map[string]string{c.key: c.value})
			if _, err := LoadConfig(); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error = %v, want %q", err, c.want)
			}
		})
	}
}

func TestLoadConfigEnvironment(t *testing.T) {
	for _, c := range []struct {
		name       string
		env        map[string]string
		production bool
		origins    int
	}{
		{"development by default, a null list is empty", map[string]string{"CORS_ORIGINS": "null"}, false, 0},
		{"production", map[string]string{"ENVIRONMENT": "production"}, true, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			baseEnv(t, c.env)
			cfg, err := LoadConfig()
			if err != nil {
				t.Fatal(err)
			}
			if cfg.IsProduction() != c.production || cfg.CORSOrigins == nil || len(cfg.CORSOrigins) != c.origins {
				t.Fatalf("production %v, origins %v", cfg.IsProduction(), cfg.CORSOrigins)
			}
		})
	}
}

// migrate needs only DATABASE_URL.
func TestLoadDatabaseURL(t *testing.T) {
	for _, c := range []struct {
		name string
		dir  func(t *testing.T)
		url  string
		want string
	}{
		{"set", func(*testing.T) {}, " postgresql://x ", "postgresql://x"},
		{"not set", func(*testing.T) {}, "-", ""},
		{"set, in a folder that is gone", func(t *testing.T) {
			gone, err := os.MkdirTemp("", "gone")
			if err != nil {
				t.Fatal(err)
			}
			t.Chdir(gone)
			t.Setenv("PWD", "")
			if err := os.Remove(gone); err != nil {
				t.Fatal(err)
			}
		}, "postgresql://x", "postgresql://x"},
	} {
		t.Run(c.name, func(t *testing.T) {
			baseEnv(t, map[string]string{"DATABASE_URL": c.url})
			c.dir(t)
			got, err := LoadDatabaseURL()
			if got != c.want || (err == nil) != (c.want != "") {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}
