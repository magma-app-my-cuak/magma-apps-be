package database

import (
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/lib/pq"

	"github.com/magma-apps/magma-apps-be/internal/infra/env"
)

func TestPostgresDSNAcceptsSpecialCharacters(t *testing.T) {
	cfg := &env.Env{
		DBHost: "::1", DBPort: 5433, DBUser: "cuak+worker", DBPass: "p@ss:/?%# word",
		DBName: "cuak / demo", DBSSLMode: "disable",
	}
	dsn := dataSourceName(cfg)
	parsed, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal("pgx rejected the DSN")
	}
	if parsed.Host != cfg.DBHost || int(parsed.Port) != cfg.DBPort || parsed.User != cfg.DBUser ||
		parsed.Password != cfg.DBPass || parsed.Database != cfg.DBName || parsed.RuntimeParams["timezone"] != "UTC" {
		t.Fatal("pgx did not preserve the database settings")
	}
	if _, err := pq.NewConnector(dsn); err != nil {
		t.Fatal("the migration driver rejected the DSN")
	}
}
