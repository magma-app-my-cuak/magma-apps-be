package database

import (
	"context"
	"database/sql"

	"github.com/jmoiron/sqlx"
)

type DB interface {
	GetContext(context.Context, any, string, ...any) error
	SelectContext(context.Context, any, string, ...any) error
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

type transactionKey struct{}

type transactionContext struct {
	db *sqlx.DB
	tx *sqlx.Tx
}

type DBGetter func(context.Context) DB

func NewDBGetter(db *sqlx.DB) DBGetter {
	return func(ctx context.Context) DB {
		if current, ok := ctx.Value(transactionKey{}).(transactionContext); ok && current.db == db {
			return current.tx
		}
		return db
	}
}

type Transactor struct{ db *sqlx.DB }

func NewTransactor(db *sqlx.DB) Transactor { return Transactor{db: db} }

func (t Transactor) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	if current, ok := ctx.Value(transactionKey{}).(transactionContext); ok && current.db == t.db {
		return fn(ctx)
	}
	tx, err := t.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(context.WithValue(ctx, transactionKey{}, transactionContext{db: t.db, tx: tx})); err != nil {
		return err
	}
	return tx.Commit()
}
