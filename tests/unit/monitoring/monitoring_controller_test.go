package monitoring_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/app/monitoring/controller"
	"github.com/magma-apps/magma-apps-be/internal/app/monitoring/service"
	"github.com/magma-apps/magma-apps-be/internal/infra/server"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
)

type operatorAuthStub struct{}

func (operatorAuthStub) MobileUser(string) (uuid.UUID, error) {
	return uuid.Nil, errx.Unauthorized
}

func (operatorAuthStub) Operator(context.Context, string) (dto.Operator, error) {
	return dto.Operator{ID: uuid.New(), Username: "op-demo", RegionIDs: []string{"dist-1"}}, nil
}

func TestMonitoringControllerBoundaryValidation(t *testing.T) {
	const validDistrictBoundary = `{"type":"MultiPolygon","coordinates":[[[[106,-7],[107,-7],[107,-6],[106,-6],[106,-7]]]]}`
	famID := uuid.MustParse("00000000-0000-4000-8000-000000000001")
	missingFamID := uuid.MustParse("00000000-0000-4000-8000-000000000099")
	repo := &monitoringRepoStub{
		regions: []dto.OperatorRegion{{
			ID:              "dist-1",
			Name:            "Kecamatan Uji",
			Level:           "district",
			Source:          "bps",
			BoundaryVersion: "2026.1",
			DataMode:        "live",
			BoundaryJSON:    validDistrictBoundary,
		}},
		rows: []entity.MonitoringRow{{
			FamilyID:   famID,
			FamilyName: "Keluarga Uji",
			Complete:   true,
			UserID:     uuid.New(),
			Name:       "Anggota Uji",
			DistrictID: "dist-1",
			Lat:        -6.5,
			Lng:        106.5,
			RecordedAt: time.Now().UTC(),
			Safety:     "safe",
		}},
	}
	svc := service.NewMonitoringService(repo, &hazardServiceStub{})
	httpServer := server.NewHTTPServer("")
	httpServer.MountMiddlewares()
	mw := middlewares.NewMiddleware(operatorAuthStub{}, "")
	controller.InitMonitoringController(httpServer.GetApp().Group("/api/v1"), svc, mw)
	app := httpServer.GetApp()

	type apiEnvelope struct {
		RequestID string          `json:"request_id"`
		Payload   json.RawMessage `json:"payload"`
	}

	for _, tc := range []struct {
		name   string
		path   string
		want   int
		verify func(t *testing.T, payload json.RawMessage)
	}{
		{name: "invalid family UUID", path: "/api/v1/operator/families/not-a-uuid", want: http.StatusUnprocessableEntity},
		{name: "non-numeric limit", path: "/api/v1/operator/families?limit=abc", want: http.StatusUnprocessableEntity},
		{name: "non-numeric zoom", path: "/api/v1/operator/map?zoom=abc", want: http.StatusUnprocessableEntity},
		{name: "bbox wrong part count", path: "/api/v1/operator/map?bbox=106,-6,107", want: http.StatusUnprocessableEntity},
		{name: "bbox inverted west>=east", path: "/api/v1/operator/map?bbox=107,-6,106,-5", want: http.StatusUnprocessableEntity},
		{name: "bbox inverted south>=north", path: "/api/v1/operator/map?bbox=106,-5,107,-6", want: http.StatusUnprocessableEntity},
		{name: "bbox lat out of bounds", path: "/api/v1/operator/map?bbox=106,-95,107,-6", want: http.StatusUnprocessableEntity},
		{name: "unknown family detail", path: "/api/v1/operator/families/" + missingFamID.String(), want: http.StatusNotFound},
		{
			name: "valid dashboard",
			path: "/api/v1/operator/dashboard",
			want: http.StatusOK,
			verify: func(t *testing.T, payload json.RawMessage) {
				t.Helper()
				var dash dto.MonitoringDashboard
				if err := json.Unmarshal(payload, &dash); err != nil {
					t.Fatalf("failed to decode dashboard payload: %v", err)
				}
				if dash.KPI.Families != 1 || dash.Districts["dist-1"] == nil {
					t.Fatalf("unexpected dashboard payload: %+v", dash)
				}
			},
		},
		{
			name: "valid map",
			path: "/api/v1/operator/map?bbox=106,-7,107,-6&zoom=12",
			want: http.StatusOK,
			verify: func(t *testing.T, payload json.RawMessage) {
				t.Helper()
				var m dto.MonitoringMap
				if err := json.Unmarshal(payload, &m); err != nil {
					t.Fatalf("failed to decode map payload: %v", err)
				}
				if len(m.Regions) != 1 || m.Regions[0].ID != "dist-1" || !json.Valid(m.Regions[0].Boundary) {
					t.Fatalf("unexpected map regions: %+v", m.Regions)
				}
				var geo struct {
					Type string `json:"type"`
				}
				if err := json.Unmarshal(m.Regions[0].Boundary, &geo); err != nil || geo.Type != "MultiPolygon" {
					t.Fatalf("expected valid MultiPolygon boundary, got %s (err=%v)", string(m.Regions[0].Boundary), err)
				}
				if m.Members.Type != "FeatureCollection" || len(m.Members.Features) != 1 {
					t.Fatalf("unexpected map members: %+v", m.Members)
				}
			},
		},
		{
			name: "valid families",
			path: "/api/v1/operator/families",
			want: http.StatusOK,
			verify: func(t *testing.T, payload json.RawMessage) {
				t.Helper()
				var page dto.MonitoringFamilyPage
				if err := json.Unmarshal(payload, &page); err != nil {
					t.Fatalf("failed to decode families payload: %v", err)
				}
				if len(page.Families) != 1 || page.Families[0].ID != famID {
					t.Fatalf("unexpected families page: %+v", page)
				}
			},
		},
		{
			name: "valid family detail",
			path: "/api/v1/operator/families/" + famID.String(),
			want: http.StatusOK,
			verify: func(t *testing.T, payload json.RawMessage) {
				t.Helper()
				var fam dto.MonitoringFamily
				if err := json.Unmarshal(payload, &fam); err != nil {
					t.Fatalf("failed to decode family detail payload: %v", err)
				}
				if fam.ID != famID || len(fam.Members) != 1 {
					t.Fatalf("unexpected family detail: %+v", fam)
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := app.Test(httptest.NewRequest(http.MethodGet, tc.path, nil))
			if err != nil {
				t.Fatal(err)
			}
			body, readErr := io.ReadAll(res.Body)
			res.Body.Close()
			if readErr != nil {
				t.Fatalf("failed reading response body: %v", readErr)
			}
			if res.StatusCode != tc.want {
				t.Fatalf("GET %s returned %d, want %d (body: %s)", tc.path, res.StatusCode, tc.want, string(body))
			}
			if tc.want == http.StatusOK {
				var env apiEnvelope
				if err := json.Unmarshal(body, &env); err != nil {
					t.Fatalf("failed to decode envelope for %s: %v (body: %s)", tc.path, err, string(body))
				}
				if env.RequestID == "" {
					t.Fatalf("expected non-empty request_id for %s", tc.path)
				}
				if tc.verify != nil {
					tc.verify(t, env.Payload)
				}
			}
		})
	}
}
