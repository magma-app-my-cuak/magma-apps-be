package service

import (
	"crypto/rand"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	inviteCodeAlphabet    = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	inviteCodeLength      = 8
	inviteCodeTTL         = 7 * 24 * time.Hour
	maxInviteCodeAttempts = 5
)

// generateInviteCode creates an 8-character CSPRNG invite code over a 32-char
// alphabet (len=32 divides 256 evenly, avoiding modulo bias).
func generateInviteCode() (string, error) {
	var raw [inviteCodeLength]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	out := make([]byte, inviteCodeLength)
	for i, b := range raw {
		out[i] = inviteCodeAlphabet[b&31]
	}
	return string(out), nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func toUTCPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	utc := t.UTC()
	return &utc
}
