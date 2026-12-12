package env

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/spf13/viper"
)

type Env struct {
	BroadcastMockOutcome          string        `mapstructure:"BROADCAST_MOCK_OUTCOME"`
	MagmaAppID                    string        `mapstructure:"MAGMA_APP_ID"`
	MagmaSecretKey                string        `mapstructure:"MAGMA_SECRET_KEY"`
	AppEnv                        string        `mapstructure:"APP_ENV"`
	DBHost                        string        `mapstructure:"DB_HOST"`
	DBPort                        int           `mapstructure:"DB_PORT"`
	DBUser                        string        `mapstructure:"DB_USER"`
	DBPass                        string        `mapstructure:"DB_PASS"`
	DBName                        string        `mapstructure:"DB_NAME"`
	DBSSLMode                     string        `mapstructure:"DB_SSL_MODE"`
	DBMaxConnection               int           `mapstructure:"DB_MAX_CONNECTION"`
	DBMaxIdleConnection           int           `mapstructure:"DB_MAX_IDLE_CONNECTION"`
	DBMaxLifetimeConnection       time.Duration `mapstructure:"DB_MAX_LIFETIME_CONNECTION"`
	DBMaxIdleTimeConnection       time.Duration `mapstructure:"DB_MAX_IDLE_TIME_CONNECTION"`
	WorkerDBMaxConnection         int           `mapstructure:"WORKER_DB_MAX_CONNECTION"`
	WorkerDBMaxIdleConnection     int           `mapstructure:"WORKER_DB_MAX_IDLE_CONNECTION"`
	WorkerDBMaxIdleTimeConnection time.Duration `mapstructure:"WORKER_DB_MAX_IDLE_TIME_CONNECTION"`
	RedisAddress                  string        `mapstructure:"REDIS_ADDR"`
	RedisPassword                 string        `mapstructure:"REDIS_PASSWORD"`
	RedisDB                       int           `mapstructure:"REDIS_DB"`
	QueueDB                       int           `mapstructure:"QUEUE_DB"`
	HTTPAddr                      string        `mapstructure:"HTTP_ADDR"`
	WorkerMetricsAddr             string        `mapstructure:"WORKER_METRICS_ADDR"`
	WorkerConcurrency             int           `mapstructure:"WORKER_CONCURRENCY"`
	DemoMode                      bool          `mapstructure:"DEMO_MODE"`
	FirebaseProjectID             string        `mapstructure:"FIREBASE_PROJECT_ID"`
	FCMServiceAccountPath         string        `mapstructure:"FCM_SERVICE_ACCOUNT_PATH"`
	FCMServiceAccountJSON         string        `mapstructure:"FCM_SERVICE_ACCOUNT_JSON"`
	MobileJWTSecret               string        `mapstructure:"MOBILE_JWT_SECRET"`
	DemoMobileToken               string        `mapstructure:"DEMO_MOBILE_TOKEN"`
	OperatorWebOrigin             string        `mapstructure:"OPERATOR_WEB_ORIGIN"`
	OperatorUsername              string        `mapstructure:"OPERATOR_USERNAME"`
	OperatorPassword              string        `mapstructure:"OPERATOR_PASSWORD"`
	OperatorRegionID              string        `mapstructure:"OPERATOR_REGION_ID"`
}

var AppEnv = getEnv()

func getEnv() *Env {
	cfg, err := load("./config/.env")
	if err != nil {
		log.Fatal().Err(err).Msg("[Env] Failed to load configuration")
	}

	log.Info().Str("environment", cfg.AppEnv).Msg("[Env] Configuration loaded")
	return cfg
}

func load(path string) (*Env, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("env")
	if err := v.ReadInConfig(); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("read configuration %s: %w", path, err)
		}
		log.Warn().Str("path", path).Msg("[Env] Config file not found, using environment variables")
	}
	v.AutomaticEnv()
	// Bind keys so Unmarshal also sees values supplied only by the process environment.
	for _, key := range []string{
		"APP_ENV", "DB_HOST", "DB_PORT", "DB_USER", "DB_PASS", "DB_NAME", "DB_SSL_MODE",
		"DB_MAX_CONNECTION", "DB_MAX_IDLE_CONNECTION", "DB_MAX_LIFETIME_CONNECTION", "DB_MAX_IDLE_TIME_CONNECTION",
		"WORKER_DB_MAX_CONNECTION", "WORKER_DB_MAX_IDLE_CONNECTION", "WORKER_DB_MAX_IDLE_TIME_CONNECTION",
		"REDIS_ADDR", "REDIS_PASSWORD", "REDIS_DB", "QUEUE_DB",
		"HTTP_ADDR", "WORKER_METRICS_ADDR", "WORKER_CONCURRENCY", "DEMO_MODE",
		"FIREBASE_PROJECT_ID", "FCM_SERVICE_ACCOUNT_PATH", "FCM_SERVICE_ACCOUNT_JSON",
		"MOBILE_JWT_SECRET", "DEMO_MOBILE_TOKEN", "OPERATOR_WEB_ORIGIN",
		"OPERATOR_USERNAME", "OPERATOR_PASSWORD", "OPERATOR_REGION_ID", "MAGMA_APP_ID", "MAGMA_SECRET_KEY", "BROADCAST_MOCK_OUTCOME",
	} {
		if err := v.BindEnv(key); err != nil {
			return nil, fmt.Errorf("bind %s: %w", key, err)
		}
	}

	// Register numeric defaults before decoding to preserve explicitly supplied zero values.
	v.SetDefault("DB_PORT", 5432)
	v.SetDefault("DB_MAX_CONNECTION", 10)
	v.SetDefault("DB_MAX_IDLE_CONNECTION", 10)
	v.SetDefault("DB_MAX_LIFETIME_CONNECTION", "15m")
	v.SetDefault("DB_MAX_IDLE_TIME_CONNECTION", "5m")
	v.SetDefault("WORKER_DB_MAX_CONNECTION", 5)
	v.SetDefault("WORKER_DB_MAX_IDLE_CONNECTION", 5)
	v.SetDefault("WORKER_DB_MAX_IDLE_TIME_CONNECTION", "5m")
	v.SetDefault("QUEUE_DB", 1)
	v.SetDefault("WORKER_CONCURRENCY", 4)

	cfg := &Env{}
	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("unmarshal configuration: %w", err)
	}
	cfg.setDefaults()
	return cfg, nil
}

func (cfg *Env) setDefaults() {
	if cfg.AppEnv == "" {
		cfg.AppEnv = "development"
	}
	if cfg.DBHost == "" {
		cfg.DBHost = "localhost"
	}
	if cfg.DBSSLMode == "" {
		cfg.DBSSLMode = "disable"
	}
	if cfg.RedisAddress == "" {
		cfg.RedisAddress = "localhost:6379"
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
	}
	if cfg.WorkerMetricsAddr == "" {
		cfg.WorkerMetricsAddr = ":9091"
	}
}

func (cfg *Env) Validate() error {
	if (cfg.MagmaAppID == "") != (cfg.MagmaSecretKey == "") {
		return errors.New("MAGMA_APP_ID and MAGMA_SECRET_KEY must be supplied together")
	}
	if cfg.OperatorWebOrigin != "" {
		origin, err := url.Parse(cfg.OperatorWebOrigin)
		if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") || origin.Hostname() == "" || strings.Contains(origin.Host, "*") ||
			origin.User != nil || (origin.Path != "" && origin.Path != "/") || origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" {
			return errors.New("OPERATOR_WEB_ORIGIN must be one HTTP or HTTPS origin without a path")
		}
	}
	if cfg.DBUser == "" || cfg.DBName == "" {
		return errors.New("DB_USER and DB_NAME are required")
	}
	if cfg.DBPort < 1 || cfg.DBPort > 65535 {
		return errors.New("DB_PORT must be between 1 and 65535")
	}
	if cfg.DBMaxConnection < 1 || cfg.WorkerDBMaxConnection < 1 ||
		cfg.DBMaxIdleConnection < 0 || cfg.WorkerDBMaxIdleConnection < 0 {
		return errors.New("database pool open limits must be positive and idle limits must be non-negative")
	}
	if cfg.DBMaxLifetimeConnection < 0 || cfg.DBMaxIdleTimeConnection < 0 || cfg.WorkerDBMaxIdleTimeConnection < 0 {
		return errors.New("database pool durations must be non-negative")
	}
	if cfg.RedisDB < 0 || cfg.QueueDB < 0 || cfg.RedisDB == cfg.QueueDB {
		return errors.New("REDIS_DB and QUEUE_DB must be distinct non-negative indices")
	}
	if cfg.WorkerConcurrency < 1 {
		return errors.New("WORKER_CONCURRENCY must be positive")
	}
	return nil
}
