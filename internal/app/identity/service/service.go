package service

import (
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
)

const (
	issuer         = "cuak"
	mobileAudience = "cuak-mobile"
	mobileTTL      = time.Hour
	operatorTTL    = 8 * time.Hour
)

var demoUser = uuid.MustParse("00000000-0000-4000-8000-000000000001")

type identityService struct {
	identityRepo contracts.IdentityRepository
	transactor   database.Transactor
	verifier     contracts.IDTokenVerifier
	mobileKey    []byte
	demoKey      string
	dummyHash    []byte
	demoMode     bool
}

func NewIdentityService(identityRepo contracts.IdentityRepository, transactor database.Transactor, verifier contracts.IDTokenVerifier, mobileKey, demoKey string, demoMode bool) contracts.IdentityService {
	dummyHash, _ := bcrypt.GenerateFromPassword([]byte("unused operator account"), bcrypt.DefaultCost)
	return &identityService{identityRepo: identityRepo, transactor: transactor, verifier: verifier, mobileKey: []byte(mobileKey), demoKey: demoKey, dummyHash: dummyHash, demoMode: demoMode}
}
