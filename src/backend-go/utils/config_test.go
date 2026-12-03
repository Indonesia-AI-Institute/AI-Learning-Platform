package utils

import (
	"os"
	"path/filepath"
	"reflect"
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
