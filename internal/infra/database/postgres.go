package database

import (
	"context"
	"net"
	"net/url"
	"strconv"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // Register the application driver.
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq" // Register the driver used by golang-migrate.

	"github.com/magma-apps/magma-apps-be/internal/infra/env"
)

func NewPgsqlConn(ctx context.Context, cfg *env.Env) (*sqlx.DB, error) {
	return connect(ctx, "pgx", cfg, cfg.DBMaxConnection, cfg.DBMaxIdleConnection, cfg.DBMaxIdleTimeConnection)
}

func NewWorkerPgsqlConn(ctx context.Context, cfg *env.Env) (*sqlx.DB, error) {
	return connect(ctx, "pgx", cfg, cfg.WorkerDBMaxConnection, cfg.WorkerDBMaxIdleConnection, cfg.WorkerDBMaxIdleTimeConnection)
}

func NewMigrationPgsqlConn(ctx context.Context, cfg *env.Env) (*sqlx.DB, error) {
	return connect(ctx, "postgres", cfg, 2, 2, cfg.DBMaxIdleTimeConnection)
}

func connect(ctx context.Context, driver string, cfg *env.Env, maxOpen, maxIdle int, maxIdleTime time.Duration) (*sqlx.DB, error) {
	db, err := sqlx.Open(driver, dataSourceName(cfg))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(maxIdle)
	db.SetConnMaxLifetime(cfg.DBMaxLifetimeConnection)
	db.SetConnMaxIdleTime(maxIdleTime)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func dataSourceName(cfg *env.Env) string {
	params := url.Values{"sslmode": {cfg.DBSSLMode}, "timezone": {"UTC"}}
	dsn := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(cfg.DBUser, cfg.DBPass),
		Host:     net.JoinHostPort(cfg.DBHost, strconv.Itoa(cfg.DBPort)),
		Path:     "/" + cfg.DBName,
		RawPath:  "/" + url.PathEscape(cfg.DBName),
		RawQuery: params.Encode(),
	}
	return dsn.String()
}
