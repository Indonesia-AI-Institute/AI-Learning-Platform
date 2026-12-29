package utils

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	// SCHOOL_TIMEZONE loads even where the system has no zone files.
	_ "time/tzdata"

	"github.com/joho/godotenv"
	"github.com/spf13/viper"
)

// Config uses the environment variable names of the retired Python
// backend's Settings, so existing .env.be files keep working. Settings the
// Python code declared but never read (DEBUG, ENABLE_RAG,
// ENABLE_STREAMING, STREAM_*, ...) are deliberately absent.
type Config struct {
	Environment  string
	Host         string
	Port         string
	DatabaseURL  string
	SecretKey    string
	CORSOrigins  []string
	CookieDomain string
	LogLevel     string
	// SetupCode unlocks first-run setup (creating the first admin). Empty
	// means one is generated at startup and logged. Go backend only.
	SetupCode string
	// EncryptionKey (ENCRYPTION_KEY, 32 bytes as base64) encrypts the AI
	// provider keys saved in Admin Settings (D-027 Q-1). It is separate
	// from SECRET_KEY so rotating the JWT key never loses stored keys.
	EncryptionKey []byte
	// LLMInternalHosts are the hosts a provider base URL may reach over
	// plain http:// (LLM_INTERNAL_HOSTS, D-027 Q-4); every other base URL
	// must be https://.
	LLMInternalHosts []string

	LLMProvider       string
	LLMModel          string
	LLMTemperature    float64
	LLMMaxTokens      int
	LLMTimeoutSeconds int
	// LLMMultimodal says the chat model takes images, so the tutor gets a
	// task's images as well as its text (PRD p.26, D-012). Admin Settings
	// replaces it later.
	LLMMultimodal bool

	OpenAIAPIKey  string
	OpenAIAPIBase string

	OpenRouterAPIKey          string
	OpenRouterAPIBase         string
	OpenRouterProviderOrder   []string
	OpenRouterAllowFallbacks  bool
	OpenRouterRequireProvider bool

	GeminiAPIKey  string
	GeminiAPIBase string

	AnthropicAPIKey string

	CustomLLMAPIKey  string
	CustomLLMBaseURL string

	EnableBanlistFilter bool
	BannedKeywords      []string

	// File storage: MinIO over S3 (PRD p.13, D-010). The API signs in
	// with the same root user the MinIO container reads from .env.be
	// (D-011: no third env file).
	S3Endpoint  string
	S3Bucket    string
	S3Region    string
	S3UseSSL    bool
	S3AccessKey string
	S3SecretKey string

	// Queue and scheduler (PRD p.9, p.27; D-016). REDIS_URL is required
	// by all three commands; the API still starts while Redis is down.
	RedisURL          string
	WorkerConcurrency int
	// SchoolLocation is the scheduler's time zone (SC-3).
	SchoolLocation *time.Location
	// SchedulerPausedJobs are skipped at their ticks (SC-7); a restart of
	// the scheduler applies a change.
	SchedulerPausedJobs []string
	// SchedulerCronOverrides is SCHEDULER_CRON_OVERRIDES as written
	// (`name=spec;name=spec`), parsed by the scheduler.
	SchedulerCronOverrides string
}

func (c *Config) IsProduction() bool { return c.Environment == "production" }

var envKeys = []string{
	"ENVIRONMENT", "HOST", "PORT", "DATABASE_URL", "SECRET_KEY", "CORS_ORIGINS",
	"COOKIE_DOMAIN", "LOG_LEVEL", "SETUP_CODE", "ENCRYPTION_KEY", "LLM_INTERNAL_HOSTS",
	"DEFAULT_LLM_PROVIDER", "DEFAULT_LLM_MODEL", "DEFAULT_TEMPERATURE", "DEFAULT_MAX_TOKENS",
	"DEFAULT_TIMEOUT", "DEFAULT_LLM_MULTIMODAL",
	"OPENAI_API_KEY", "OPENAI_API_BASE",
	"OPENROUTER_API_KEY", "OPENROUTER_API_BASE", "OPENROUTER_PROVIDER_ORDER",
	"OPENROUTER_ALLOW_FALLBACKS", "OPENROUTER_REQUIRE_PROVIDER",
	"GEMINI_API_KEY", "GEMINI_API_BASE", "ANTHROPIC_API_KEY",
	"CUSTOM_LLM_API_KEY", "CUSTOM_LLM_BASE_URL",
	"ENABLE_BANLIST_FILTER", "BANNED_KEYWORDS",
	"S3_ENDPOINT", "S3_BUCKET", "S3_REGION", "S3_USE_SSL", "MINIO_ROOT_USER", "MINIO_ROOT_PASSWORD",
	"REDIS_URL", "WORKER_CONCURRENCY", "SCHOOL_TIMEZONE", "SCHEDULER_PAUSED_JOBS", "SCHEDULER_CRON_OVERRIDES",
}

// LoadConfig reads the process environment, after loading .env.be from the
// repository root the same way the Python backend does. Variables already
// set in the environment win over the file.
func LoadConfig() (*Config, error) {
	loadEnvFile()

	v := viper.New()

	defaults := map[string]any{
		"ENVIRONMENT":                 "development",
		"HOST":                        "0.0.0.0",
		"PORT":                        "8000",
		"LOG_LEVEL":                   "INFO",
		"DEFAULT_LLM_PROVIDER":        "openai",
		"DEFAULT_LLM_MODEL":           "gpt-4o",
		"DEFAULT_TEMPERATURE":         "0.7",
		"DEFAULT_MAX_TOKENS":          "2048",
		"DEFAULT_TIMEOUT":             "60",
		"DEFAULT_LLM_MULTIMODAL":      "false",
		"OPENAI_API_BASE":             "https://api.openai.com/v1",
		"OPENROUTER_API_BASE":         "https://openrouter.ai/api/v1",
		"OPENROUTER_ALLOW_FALLBACKS":  "true",
		"OPENROUTER_REQUIRE_PROVIDER": "false",
		"GEMINI_API_BASE":             "https://generativelanguage.googleapis.com/v1beta/openai",
		"ENABLE_BANLIST_FILTER":       "true",
		"BANNED_KEYWORDS":             `["illegal", "exploit", "bypass"]`,
		"S3_BUCKET":                   "ailearning",
		"S3_REGION":                   "us-east-1",
		"S3_USE_SSL":                  "false",
		"WORKER_CONCURRENCY":          "10",
		"SCHOOL_TIMEZONE":             "Asia/Jakarta",
	}
	for k, val := range defaults {
		v.SetDefault(k, val)
	}
	for _, k := range envKeys {
		_ = v.BindEnv(k) // fails only without a key
	}

	str := func(k string) string { return strings.TrimSpace(v.GetString(k)) }
	cfg := &Config{
		Environment:            str("ENVIRONMENT"),
		Host:                   str("HOST"),
		Port:                   str("PORT"),
		DatabaseURL:            str("DATABASE_URL"),
		SecretKey:              v.GetString("SECRET_KEY"),
		CookieDomain:           str("COOKIE_DOMAIN"),
		LogLevel:               str("LOG_LEVEL"),
		SetupCode:              str("SETUP_CODE"),
		LLMInternalHosts:       splitCSV(strings.ToLower(str("LLM_INTERNAL_HOSTS"))),
		LLMProvider:            strings.ToLower(str("DEFAULT_LLM_PROVIDER")),
		LLMModel:               str("DEFAULT_LLM_MODEL"),
		OpenAIAPIKey:           str("OPENAI_API_KEY"),
		OpenAIAPIBase:          str("OPENAI_API_BASE"),
		OpenRouterAPIKey:       str("OPENROUTER_API_KEY"),
		OpenRouterAPIBase:      str("OPENROUTER_API_BASE"),
		GeminiAPIKey:           str("GEMINI_API_KEY"),
		GeminiAPIBase:          str("GEMINI_API_BASE"),
		AnthropicAPIKey:        str("ANTHROPIC_API_KEY"),
		CustomLLMAPIKey:        str("CUSTOM_LLM_API_KEY"),
		CustomLLMBaseURL:       str("CUSTOM_LLM_BASE_URL"),
		S3Endpoint:             str("S3_ENDPOINT"),
		S3Bucket:               str("S3_BUCKET"),
		S3Region:               str("S3_REGION"),
		S3AccessKey:            str("MINIO_ROOT_USER"),
		S3SecretKey:            v.GetString("MINIO_ROOT_PASSWORD"),
		RedisURL:               str("REDIS_URL"),
		SchedulerPausedJobs:    splitCSV(str("SCHEDULER_PAUSED_JOBS")),
		SchedulerCronOverrides: str("SCHEDULER_CRON_OVERRIDES"),
	}

	var errs []error
	collect := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}
	var err error
	cfg.LLMTemperature, err = strconv.ParseFloat(str("DEFAULT_TEMPERATURE"), 64)
	collect(wrapField("DEFAULT_TEMPERATURE", err))
	cfg.LLMMaxTokens, err = strconv.Atoi(str("DEFAULT_MAX_TOKENS"))
	collect(wrapField("DEFAULT_MAX_TOKENS", err))
	cfg.LLMTimeoutSeconds, err = strconv.Atoi(str("DEFAULT_TIMEOUT"))
	collect(wrapField("DEFAULT_TIMEOUT", err))
	cfg.OpenRouterAllowFallbacks, err = parseBool(str("OPENROUTER_ALLOW_FALLBACKS"))
	collect(wrapField("OPENROUTER_ALLOW_FALLBACKS", err))
	cfg.OpenRouterRequireProvider, err = parseBool(str("OPENROUTER_REQUIRE_PROVIDER"))
	collect(wrapField("OPENROUTER_REQUIRE_PROVIDER", err))
	cfg.EnableBanlistFilter, err = parseBool(str("ENABLE_BANLIST_FILTER"))
	collect(wrapField("ENABLE_BANLIST_FILTER", err))
	cfg.BannedKeywords, err = parseJSONList(str("BANNED_KEYWORDS"))
	collect(wrapField("BANNED_KEYWORDS", err))
	cfg.CORSOrigins, err = parseJSONList(str("CORS_ORIGINS"))
	collect(wrapField("CORS_ORIGINS", err))
	cfg.OpenRouterProviderOrder = splitCSV(str("OPENROUTER_PROVIDER_ORDER"))
	cfg.LLMMultimodal, err = parseBool(str("DEFAULT_LLM_MULTIMODAL"))
	collect(wrapField("DEFAULT_LLM_MULTIMODAL", err))
	cfg.EncryptionKey, err = parseEncryptionKey(str("ENCRYPTION_KEY"))
	collect(err)
	cfg.S3UseSSL, err = parseBool(str("S3_USE_SSL"))
	collect(wrapField("S3_USE_SSL", err))
	cfg.WorkerConcurrency, err = strconv.Atoi(str("WORKER_CONCURRENCY"))
	if err == nil && cfg.WorkerConcurrency < 1 {
		err = errors.New("must be at least 1")
	}
	collect(wrapField("WORKER_CONCURRENCY", err))
	cfg.SchoolLocation, err = time.LoadLocation(str("SCHOOL_TIMEZONE"))
	collect(wrapField("SCHOOL_TIMEZONE", err))

	collect(cfg.validate())
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return cfg, nil
}

// validate mirrors the Python backend's Critical Rule 6: SECRET_KEY and
// CORS_ORIGINS have no usable default, so a deployment that forgets them
// fails at startup instead of signing tokens with an empty key or opening
// CORS to every origin.
func (c *Config) validate() error {
	var errs []error
	if len(c.SecretKey) < 32 {
		errs = append(errs, errors.New("SECRET_KEY must be a random string of at least 32 characters "+
			"(it signs every JWT) — set it in .env.be, see .env.be.example"))
	}
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if c.CORSOrigins == nil {
		errs = append(errs, errors.New(`CORS_ORIGINS is required, e.g. CORS_ORIGINS=["http://localhost:3000"]`))
	}
	// Class files live only in the bucket, so the API cannot run without it.
	if c.S3Endpoint == "" || c.S3AccessKey == "" || c.S3SecretKey == "" {
		errs = append(errs, errors.New("S3_ENDPOINT, MINIO_ROOT_USER and MINIO_ROOT_PASSWORD are required "+
			"(file storage, e.g. S3_ENDPOINT=minio:9000) — see .env.be.example"))
	}
	if c.RedisURL == "" {
		errs = append(errs, errors.New("REDIS_URL is required (job queue, e.g. redis://:password@redis:6379/0) — see .env.be.example"))
	}
	return errors.Join(errs...)
}

// parseEncryptionKey reads ENCRYPTION_KEY: required, 32 bytes as base64.
func parseEncryptionKey(raw string) ([]byte, error) {
	const help = "ENCRYPTION_KEY must be 32 random bytes as base64 (it encrypts the AI provider keys), " +
		"e.g. `openssl rand -base64 32` — set it in .env.be, see .env.be.example"
	if raw == "" {
		return nil, errors.New(help)
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(key) != 32 {
		return nil, errors.New(help)
	}
	return key, nil
}

// loadEnvFile looks for the same files, in the same order, as the Python
// backend's load_env_file(): .env.be then .env at the repository root (the
// first directory upward containing .git), then .env in the working
// directory. Only the first one found is loaded.
// LoadDatabaseURL reads only DATABASE_URL (from the environment or
// .env.be), for `backend-go migrate`, which runs before the services and
// must not need their settings (S3, Redis, keys).
func LoadDatabaseURL() (string, error) {
	loadEnvFile()
	u := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if u == "" {
		return "", errors.New("DATABASE_URL is not set")
	}
	return u, nil
}

func loadEnvFile() {
	cwd, _ := os.Getwd() // "" when it is gone: then no file is found below
	root := cwd
	for dir := cwd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			root = dir
			break
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	for _, p := range []string{
		filepath.Join(root, ".env.be"),
		filepath.Join(root, ".env"),
		filepath.Join(cwd, ".env"),
	} {
		if _, err := os.Stat(p); err == nil {
			_ = godotenv.Load(p)
			return
		}
	}
}

func wrapField(name string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", name, err)
}

// parseBool accepts what pydantic accepts for a bool setting.
func parseBool(s string) (bool, error) {
	switch strings.ToLower(s) {
	case "1", "true", "t", "yes", "y", "on":
		return true, nil
	case "0", "false", "f", "no", "n", "off":
		return false, nil
	}
	return false, fmt.Errorf("invalid boolean %q", s)
}

// parseJSONList decodes a list setting the way pydantic-settings does: as a
// JSON array. An empty value means "not set" (nil).
func parseJSONList(s string) ([]string, error) {
	if s == "" {
		return nil, nil
	}
	var out []string
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil, fmt.Errorf(`must be a JSON array of strings, e.g. ["a", "b"]: %w`, err)
	}
	if out == nil {
		out = []string{}
	}
	return out, nil
}

func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
