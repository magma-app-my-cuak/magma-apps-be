package main

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/rs/zerolog/log"

	dbfiles "github.com/magma-apps/magma-apps-be/database"
	identityRepo "github.com/magma-apps/magma-apps-be/internal/app/identity/repository"
	identitySvc "github.com/magma-apps/magma-apps-be/internal/app/identity/service"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
	"github.com/magma-apps/magma-apps-be/internal/infra/env"
)

func main() {
	if len(os.Args) != 2 {
		log.Error().Msg("[Migration] Use up, down-one, seed-demo, or provision-operator")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		log.Error().Err(err).Msg("[Migration] Command failed")
		os.Exit(1)
	}
}

func run(command string) error {
	switch command {
	case "up", "down-one", "seed-demo", "provision-operator":
	default:
		return errors.New("use up, down-one, seed-demo, or provision-operator")
	}
	cfg := env.AppEnv
	if err := cfg.Validate(); err != nil {
		return err
	}
	if command == "seed-demo" && !cfg.DemoMode {
		return errors.New("seed-demo requires DEMO_MODE=true")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.NewMigrationPgsqlConn(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	if command == "provision-operator" {
		operatorRepo := identityRepo.NewIdentityRepository(database.NewDBGetter(db))
		return identitySvc.NewIdentityService(operatorRepo, database.NewTransactor(db), nil, "", "", false).ProvisionOperator(ctx, cfg.OperatorUsername, cfg.OperatorPassword, cfg.OperatorRegionID)
	}
	if command == "seed-demo" {
		seed, err := dbfiles.Files.ReadFile("seed/demo.sql")
		if err != nil {
			return err
		}
		return database.NewTransactor(db).WithinTransaction(ctx, func(txCtx context.Context) error {
			_, err := database.NewDBGetter(db)(txCtx).ExecContext(txCtx, string(seed))
			return err
		})
	}
	source, err := iofs.New(dbfiles.Files, "migrations")
	if err != nil {
		return err
	}
	driver, err := postgres.WithInstance(db.DB, &postgres.Config{StatementTimeout: 30 * time.Second})
	if err != nil {
		return err
	}
	migrator, err := migrate.NewWithInstance("iofs", source, "postgres", driver)
	if err != nil {
		_ = driver.Close()
		return err
	}
	defer migrator.Close()
	if command == "up" {
		err = migrator.Up()
	} else {
		err = migrator.Steps(-1)
	}
	if errors.Is(err, migrate.ErrNoChange) {
		return nil
	}
	return err
}
