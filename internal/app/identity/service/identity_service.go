package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

func (s *identityService) LoginMobile(ctx context.Context, req dto.MobileLoginRequest) (dto.MobileSession, error) {
	if (req.IDToken == "") == (req.DemoToken == "") || len(req.IDToken) > 8192 || len(req.DemoToken) > 1024 {
		return dto.MobileSession{}, errx.Invalid("provide one ID token or demo token")
	}
	if len(s.mobileKey) < 32 {
		return dto.MobileSession{}, errx.Unavailable
	}
	var id uuid.UUID
	if req.DemoToken != "" {
		provided := sha256.Sum256([]byte(req.DemoToken))
		configured := sha256.Sum256([]byte(s.demoKey))
		if len(s.demoKey) < 32 || subtle.ConstantTimeCompare(provided[:], configured[:]) != 1 {
			return dto.MobileSession{}, errx.Unauthorized
		}
		exists, err := s.identityRepo.UserExists(ctx, demoUser)
		if err != nil {
			return dto.MobileSession{}, err
		}
		if !exists {
			return dto.MobileSession{}, errx.Unauthorized
		}
		id = demoUser
	} else {
		if s.verifier == nil {
			return dto.MobileSession{}, errx.Unavailable
		}
		uid, err := s.verifier.Verify(ctx, req.IDToken)
		if err != nil {
			return dto.MobileSession{}, err
		}
		id, err = s.identityRepo.ResolveFirebaseUser(ctx, uuid.New(), uid)
		if err != nil {
			return dto.MobileSession{}, err
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	expiresAt := now.Add(mobileTTL)
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Issuer: issuer, Subject: id.String(), Audience: jwt.ClaimStrings{mobileAudience},
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(expiresAt),
	})
	signed, err := token.SignedString(s.mobileKey)
	return dto.MobileSession{AccessToken: signed, TokenType: "Bearer", ExpiresAt: expiresAt}, err
}

func (s *identityService) MobileUser(raw string) (uuid.UUID, error) {
	if len(s.mobileKey) < 32 || raw == "" || len(raw) > 4096 {
		return uuid.Nil, errx.Unauthorized
	}
	claims := &jwt.RegisteredClaims{}
	_, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) { return s.mobileKey, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(issuer), jwt.WithAudience(mobileAudience), jwt.WithExpirationRequired())
	if err != nil {
		return uuid.Nil, errx.Unauthorized
	}
	id, err := uuid.Parse(claims.Subject)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, errx.Unauthorized
	}
	return id, nil
}

func (s *identityService) LoginOperator(ctx context.Context, req dto.OperatorLoginRequest) (string, time.Time, error) {
	username := strings.TrimSpace(req.Username)
	if username == "" || len(username) > 128 || req.Password == "" || len(req.Password) > 72 {
		return "", time.Time{}, errx.Unauthorized
	}
	id, hash, err := s.identityRepo.OperatorCredentials(ctx, username)
	if errors.Is(err, errx.Unauthorized) {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(req.Password))
		return "", time.Time{}, errx.Unauthorized
	}
	if err != nil {
		return "", time.Time{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil {
		return "", time.Time{}, errx.Unauthorized
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", time.Time{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(secret[:])
	expiresAt := time.Now().UTC().Add(operatorTTL)
	return token, expiresAt, s.identityRepo.CreateOperatorSession(ctx, id, sessionHash(token), expiresAt, hash)
}

func sessionHash(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

func (s *identityService) Operator(ctx context.Context, token string) (dto.Operator, error) {
	if len(token) != 43 {
		return dto.Operator{}, errx.Unauthorized
	}
	return s.identityRepo.GetOperatorSession(ctx, sessionHash(token))
}

func (s *identityService) ListOperatorRegions(ctx context.Context, operatorID uuid.UUID, regionID string) ([]dto.OperatorRegion, error) {
	if len(regionID) > 128 {
		return nil, errx.Invalid("region_id is too long")
	}
	regions, err := s.identityRepo.ListOperatorRegions(ctx, operatorID, regionID, s.demoMode)
	if err != nil {
		return nil, err
	}
	if regionID != "" && len(regions) == 0 {
		return nil, errx.Forbidden
	}
	for index := range regions {
		regions[index].Boundary = json.RawMessage(regions[index].BoundaryJSON)
	}
	return regions, nil
}

func (s *identityService) LogoutOperator(ctx context.Context, token string) error {
	return s.identityRepo.RevokeOperatorSession(ctx, sessionHash(token))
}

func (s *identityService) ProvisionOperator(ctx context.Context, username, password, region string) error {
	username, region = strings.TrimSpace(username), strings.TrimSpace(region)
	if username == "" || len(username) > 128 || len(password) < 12 || len(password) > 72 || region == "" || len(region) > 128 {
		return errx.Invalid("operator username, password of 12–72 bytes, and region ID are required")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.transactor.WithinTransaction(ctx, func(txCtx context.Context) error {
		operatorID, err := s.identityRepo.UpsertOperator(txCtx, uuid.New(), username, string(hash))
		if err != nil {
			return err
		}
		if err := s.identityRepo.AssignOperatorRegion(txCtx, operatorID, region); err != nil {
			return err
		}
		return s.identityRepo.RevokeOperatorSessions(txCtx, operatorID)
	})
}
