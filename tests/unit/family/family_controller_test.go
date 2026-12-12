package family_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/app/family/controller"
	"github.com/magma-apps/magma-apps-be/internal/app/family/service"
	"github.com/magma-apps/magma-apps-be/internal/infra/server"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
)

type authStub struct {
	middlewares.IdentityAuthenticator
	userID uuid.UUID
}

func (a authStub) MobileUser(token string) (uuid.UUID, error) {
	if token == "valid-mobile-jwt" {
		return a.userID, nil
	}
	return uuid.Nil, errx.Unauthorized
}

func (a authStub) Operator(context.Context, string) (dto.Operator, error) {
	return dto.Operator{}, errx.Unauthorized
}

func setupFamilyHTTPApp(t *testing.T, svc contracts.FamilyService, userID uuid.UUID) *fiber.App {
	t.Helper()
	httpServer := server.NewHTTPServer("")
	httpServer.MountMiddlewares()
	mw := middlewares.NewMiddleware(authStub{userID: userID}, "")
	app := httpServer.GetApp()
	controller.InitFamilyController(app.Group("/api/v1"), svc, mw)
	return app
}

func doFamilyReq(t *testing.T, app *fiber.App, method, path, token, body string) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = bytes.NewBufferString(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, raw
}

func TestFamilyRoutesRequireMobileAuth(t *testing.T) {
	app := setupFamilyHTTPApp(t, service.NewFamilyService(newFamilyRepoMock()), uuid.New())
	id := uuid.NewString()
	uid := uuid.NewString()
	pid := uuid.NewString()

	routes := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/families"},
		{http.MethodGet, "/api/v1/families"},
		{http.MethodPost, "/api/v1/families/join"},
		{http.MethodGet, "/api/v1/families/" + id},
		{http.MethodPost, "/api/v1/families/" + id + "/invite/rotate"},
		{http.MethodPatch, "/api/v1/families/" + id + "/members/" + uid},
		{http.MethodDelete, "/api/v1/families/" + id + "/members/" + uid},
		{http.MethodGet, "/api/v1/families/" + id + "/places"},
		{http.MethodPost, "/api/v1/families/" + id + "/places"},
		{http.MethodDelete, "/api/v1/families/" + id + "/places/" + pid},
		{http.MethodPost, "/api/v1/families/" + id + "/pings"},
		{http.MethodGet, "/api/v1/families/" + id + "/timeline"},
		{http.MethodGet, "/api/v1/families/" + id + "/map"},
	}

	for _, r := range routes {
		for _, tok := range []string{"", "bad-token"} {
			status, _ := doFamilyReq(t, app, r.method, r.path, tok, `{}`)
			if status != http.StatusUnauthorized {
				t.Fatalf("%s %s (tok=%q) returned %d, want 401", r.method, r.path, tok, status)
			}
		}
	}
}

func TestJoinRoutePrecedenceAndRateLimit(t *testing.T) {
	repo := newFamilyRepoMock()
	userID := uuid.New()
	familyID := uuid.New()
	future := time.Now().UTC().Add(time.Hour)
	repo.familyLookup["JOIN2345"] = dto.FamilyLookup{ID: familyID, Name: "Keluarga Uji", InviteCode: "JOIN2345", InviteExpiresAt: &future}

	app := setupFamilyHTTPApp(t, service.NewFamilyServiceWithTransactor(repo, &spyTxRunner{}), userID)

	// 1st call succeeds (200) -> confirms /families/join is NOT shadowed by /:id.
	status, raw := doFamilyReq(t, app, http.MethodPost, "/api/v1/families/join", "valid-mobile-jwt", `{"invite_code":"JOIN2345"}`)
	if status != http.StatusOK {
		t.Fatalf("expected 200 on first join, got %d (%s)", status, string(raw))
	}

	// Next 11 calls hit service (409 conflict since already member) within 12/min budget.
	for i := 0; i < 11; i++ {
		st, _ := doFamilyReq(t, app, http.MethodPost, "/api/v1/families/join", "valid-mobile-jwt", `{"invite_code":"JOIN2345"}`)
		if st != http.StatusConflict {
			t.Fatalf("attempt %d returned %d, want 409", i+2, st)
		}
	}

	// 13th request must be rate limited (429) with APIError envelope.
	status, raw = doFamilyReq(t, app, http.MethodPost, "/api/v1/families/join", "valid-mobile-jwt", `{"invite_code":"JOIN2345"}`)
	if status != http.StatusTooManyRequests {
		t.Fatalf("13th request returned %d, want 429 (%s)", status, string(raw))
	}
	var errEnv struct {
		RequestID string `json:"request_id"`
		Payload   struct {
			Error struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(raw, &errEnv); err != nil {
		t.Fatal(err)
	}
	if errEnv.RequestID == "" || errEnv.Payload.Error.Code != http.StatusTooManyRequests {
		t.Fatalf("unexpected 429 APIError envelope: %+v", errEnv)
	}
}

func TestFamilyControllersContractStatusAndUUPDP(t *testing.T) {
	repo := newFamilyRepoMock()
	userID := uuid.New()
	member2 := uuid.New()
	familyID := uuid.New()
	exp := time.Now().UTC().Add(48 * time.Hour)

	repo.families = []dto.Family{{ID: familyID, Name: "Keluarga Merapi", Role: "coordinator", InviteCode: "ABCD2345", InviteExpiresAt: &exp, MemberCount: 2}}
	repo.familyExists[familyID] = true
	repo.familyDetails[familyID] = dto.FamilyDetail{ID: familyID, Name: "Keluarga Merapi", InviteCode: "ABCD2345", InviteExpiresAt: &exp}
	repo.memberRoles[familyID] = map[uuid.UUID]string{userID: "coordinator", member2: "member"}
	repo.memberSummaries[familyID] = []dto.FamilyMemberSummary{
		{UserID: userID, DisplayName: "Andi", Role: "coordinator", SharingMode: "always", JoinedAt: time.Now().UTC()},
		{UserID: member2, DisplayName: "Budi", Role: "member", SharingMode: "always", JoinedAt: time.Now().UTC()},
	}
	repo.pingActors[familyID] = map[uuid.UUID]dto.PingActorContext{userID: {FamilyName: "Keluarga Merapi", ActorName: "Andi"}}

	app := setupFamilyHTTPApp(t, service.NewFamilyServiceWithTransactor(repo, &spyTxRunner{}), userID)
	const tok = "valid-mobile-jwt"

	// 400 on invalid UUID path params & malformed JSON.
	for _, tc := range []struct {
		method, path, body string
	}{
		{http.MethodPost, "/api/v1/families", "{bad"},
		{http.MethodGet, "/api/v1/families/not-a-uuid", ""},
		{http.MethodPatch, "/api/v1/families/" + familyID.String() + "/members/bad-uuid", `{"role":"member"}`},
		{http.MethodDelete, "/api/v1/families/" + familyID.String() + "/places/bad-uuid", ""},
	} {
		st, _ := doFamilyReq(t, app, tc.method, tc.path, tok, tc.body)
		if st != http.StatusBadRequest {
			t.Fatalf("%s %s returned %d, want 400", tc.method, tc.path, st)
		}
	}

	// 201 on POST /families, POST /places, POST /pings.
	st, rawCreate := doFamilyReq(t, app, http.MethodPost, "/api/v1/families", tok, `{"name":"Keluarga Baru"}`)
	if st != http.StatusCreated {
		t.Fatalf("POST /families returned %d (%s)", st, string(rawCreate))
	}
	st, rawPlace := doFamilyReq(t, app, http.MethodPost, "/api/v1/families/"+familyID.String()+"/places", tok, `{"name":"Posko","category":"assembly_point","lat":-7.79,"lng":110.36}`)
	if st != http.StatusCreated {
		t.Fatalf("POST /places returned %d (%s)", st, string(rawPlace))
	}
	st, rawPing := doFamilyReq(t, app, http.MethodPost, "/api/v1/families/"+familyID.String()+"/pings", tok, `{"message":"Apa kabar?"}`)
	if st != http.StatusCreated {
		t.Fatalf("POST /pings returned %d (%s)", st, string(rawPing))
	}

	// 200 on GET /families, GET /families/:id, POST /invite/rotate, PATCH member, DELETE member/place, GET places, GET timeline.
	st, rawList := doFamilyReq(t, app, http.MethodGet, "/api/v1/families", tok, "")
	if st != http.StatusOK {
		t.Fatalf("GET /families returned %d", st)
	}
	st, rawDetail := doFamilyReq(t, app, http.MethodGet, "/api/v1/families/"+familyID.String(), tok, "")
	if st != http.StatusOK {
		t.Fatalf("GET /families/:id returned %d", st)
	}
	st, _ = doFamilyReq(t, app, http.MethodPost, "/api/v1/families/"+familyID.String()+"/invite/rotate", tok, "")
	if st != http.StatusOK {
		t.Fatalf("POST /invite/rotate returned %d", st)
	}
	st, _ = doFamilyReq(t, app, http.MethodPatch, "/api/v1/families/"+familyID.String()+"/members/"+member2.String(), tok, `{"role":"coordinator"}`)
	if st != http.StatusOK {
		t.Fatalf("PATCH member returned %d", st)
	}
	st, rawDelMember := doFamilyReq(t, app, http.MethodDelete, "/api/v1/families/"+familyID.String()+"/members/"+member2.String(), tok, "")
	if st != http.StatusOK || !strings.Contains(string(rawDelMember), `"deleted"`) {
		t.Fatalf("DELETE member returned %d (%s)", st, string(rawDelMember))
	}
	st, _ = doFamilyReq(t, app, http.MethodGet, "/api/v1/families/"+familyID.String()+"/places", tok, "")
	if st != http.StatusOK {
		t.Fatalf("GET places returned %d", st)
	}
	st, rawDelPlace := doFamilyReq(t, app, http.MethodDelete, "/api/v1/families/"+familyID.String()+"/places/"+uuid.NewString(), tok, "")
	if st != http.StatusOK || !strings.Contains(string(rawDelPlace), `"deleted"`) {
		t.Fatalf("DELETE place returned %d (%s)", st, string(rawDelPlace))
	}
	st, _ = doFamilyReq(t, app, http.MethodGet, "/api/v1/families/"+familyID.String()+"/timeline?limit=10", tok, "")
	if st != http.StatusOK {
		t.Fatalf("GET timeline returned %d", st)
	}
	st, _ = doFamilyReq(t, app, http.MethodGet, "/api/v1/families/"+familyID.String()+"/timeline?limit=101", tok, "")
	if st != http.StatusUnprocessableEntity {
		t.Fatalf("GET timeline limit=101 returned %d, want 422", st)
	}

	// UU PDP check across family responses.
	for _, body := range [][]byte{rawCreate, rawList, rawDetail} {
		s := string(body)
		for _, forbidden := range []string{"phone_e164", "fcm_token", "emergency_contact"} {
			if strings.Contains(s, forbidden) {
				t.Fatalf("UU PDP violation: response leaked %q: %s", forbidden, s)
			}
		}
	}
}
