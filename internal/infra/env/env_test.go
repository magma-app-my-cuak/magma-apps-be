package env

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadConfigFileAndEnvironmentOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	contents := "DB_HOST=localhost\nDB_USER=cuak\nDB_NAME=cuak\nDB_MAX_LIFETIME_CONNECTION=12m\nREDIS_DB=2\nQUEUE_DB=3\nWORKER_CONCURRENCY=6\n"
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DB_HOST", "")
	t.Setenv("DB_MAX_LIFETIME_CONNECTION", "")
	t.Setenv("REDIS_DB", "")
	t.Setenv("QUEUE_DB", "")
	t.Setenv("WORKER_CONCURRENCY", "")
	cfg, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DBHost != "localhost" || cfg.DBMaxLifetimeConnection != 12*time.Minute || cfg.RedisDB != 2 || cfg.QueueDB != 3 || cfg.WorkerConcurrency != 6 {
		t.Fatal("unexpected config from file")
	}
	t.Setenv("DB_HOST", "db")
	cfg, err = load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DBHost != "db" || cfg.QueueDB != 3 {
		t.Fatal("unexpected config after environment override")
	}
	t.Setenv("DB_USER", "cuak")
	t.Setenv("DB_NAME", "cuak")
	t.Setenv("REDIS_DB", "2")
	t.Setenv("QUEUE_DB", "0")
	t.Setenv("DEMO_MODE", "true")
	cfg, err = load(filepath.Join(t.TempDir(), ".env"))
	if err != nil {
		t.Fatalf("server environment without a file should be supported: %v", err)
	}
	if cfg.DBHost != "db" || cfg.QueueDB != 0 || !cfg.DemoMode {
		t.Fatal("environment-only values were not decoded")
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid config from environment only: %v", err)
	}
}

func TestLoadFCMServiceAccountOptionalConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	contents := "DB_USER=cuak\nDB_NAME=cuak\nREDIS_DB=0\nQUEUE_DB=1\nFCM_SERVICE_ACCOUNT_PATH=/secrets/fcm.json\n"
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DB_USER", "")
	t.Setenv("DB_NAME", "")
	t.Setenv("REDIS_DB", "")
	t.Setenv("QUEUE_DB", "")
	t.Setenv("FCM_SERVICE_ACCOUNT_PATH", "")
	t.Setenv("FCM_SERVICE_ACCOUNT_JSON", "")

	cfg, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.FCMServiceAccountPath != "/secrets/fcm.json" || cfg.FCMServiceAccountJSON != "" {
		t.Fatalf("unexpected FCM config from file: path=%q json=%q", cfg.FCMServiceAccountPath, cfg.FCMServiceAccountJSON)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() should accept FCM_SERVICE_ACCOUNT_PATH: %v", err)
	}

	const rawJSON = `{"project_id":"find-my-cuak","client_email":"fcm@example.iam.gserviceaccount.com"}`
	t.Setenv("DB_USER", "cuak")
	t.Setenv("DB_NAME", "cuak")
	t.Setenv("REDIS_DB", "0")
	t.Setenv("QUEUE_DB", "1")
	t.Setenv("FCM_SERVICE_ACCOUNT_PATH", "")
	t.Setenv("FCM_SERVICE_ACCOUNT_JSON", rawJSON)

	cfg, err = load(filepath.Join(t.TempDir(), ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.FCMServiceAccountJSON != rawJSON {
		t.Fatalf("FCMServiceAccountJSON = %q, want %q", cfg.FCMServiceAccountJSON, rawJSON)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() should accept FCM_SERVICE_ACCOUNT_JSON from env: %v", err)
	}

	t.Setenv("FCM_SERVICE_ACCOUNT_JSON", "")
	cfg, err = load(filepath.Join(t.TempDir(), ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.FCMServiceAccountPath != "" || cfg.FCMServiceAccountJSON != "" {
		t.Fatal("expected empty FCM credentials when unset")
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() must allow empty FCM credentials in dev: %v", err)
	}
}
