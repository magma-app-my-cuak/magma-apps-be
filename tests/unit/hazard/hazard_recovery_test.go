package hazard_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
	"github.com/magma-apps/magma-apps-be/internal/app/hazard/service"
	"github.com/magma-apps/magma-apps-be/pkg/magma"
)

type snapshotStore struct {
	snapshot entity.HazardSnapshot
	hasLive  bool
	saves    int
}

func (r *snapshotStore) ListHazardSnapshots(context.Context, bool) ([]entity.HazardSnapshot, error) {
	return []entity.HazardSnapshot{r.snapshot}, nil
}

func (r *snapshotStore) GetLiveHazardSnapshot(context.Context, string) (entity.HazardSnapshot, bool, error) {
	return r.snapshot, r.hasLive, nil
}

func (r *snapshotStore) UpsertHazardSnapshot(_ context.Context, feed string, items []dto.Hazard, _ json.RawMessage, fetchedAt time.Time) error {
	encoded, err := json.Marshal(items)
	if err != nil {
		return err
	}
	r.snapshot = entity.HazardSnapshot{Feed: feed, Mode: "live", ItemsJSON: string(encoded), FetchedAt: fetchedAt}
	r.hasLive = true
	r.saves++
	return nil
}

func (r *snapshotStore) EnqueueHazardOutbox(context.Context, uuid.UUID, string, []byte) error {
	return nil
}

func TestUpstreamFailurePreservesLastHazardSnapshot(t *testing.T) {
	var unavailable atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/api/login/stakeholder":
			fmt.Fprint(w, `{"token":"fixture-token"}`)
		case "/api/v2/volcano/list":
			if unavailable.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			fmt.Fprint(w, `[{"ga_code":"X","ga_nama_gapi":"Gunung Uji","ga_lat_gapi":-8.1,"ga_lon_gapi":112.9}]`)
		default:
			http.NotFound(w, req)
		}
	}))
	defer upstream.Close()

	ctx := context.Background()
	repo := &snapshotStore{}
	client := magma.NewClient(upstream.URL, "fixture", "fixture-secret")
	worker := service.NewHazardJobService(repo, client)
	readService := service.NewHazardService(repo, true)
	if err := worker.SyncHazardFeed(ctx, "volcanoes"); err != nil {
		t.Fatal(err)
	}
	before, err := readService.GetHazardFeed(ctx, "volcanoes")
	if err != nil || before.Status != "available" {
		t.Fatalf("expected fresh snapshot, got %+v (%v)", before, err)
	}

	unavailable.Store(true)
	repo.snapshot.FetchedAt = time.Now().UTC().Add(-26 * time.Minute)
	aged := repo.snapshot
	if err := worker.SyncHazardFeed(ctx, "volcanoes"); err == nil {
		t.Fatal("expected MAGMA poll failure")
	}
	after, err := readService.GetHazardFeed(ctx, "volcanoes")
	if err != nil {
		t.Fatal(err)
	}
	if repo.saves != 1 || repo.snapshot != aged || after.Status != "stale" || !after.Stale ||
		after.FetchedAt == nil || !after.FetchedAt.Equal(aged.FetchedAt) ||
		len(after.Items) != 1 || after.Items[0].ID != "X" || after.Mode != "live" {
		t.Fatalf("failure changed the last good snapshot or failed to mark it stale: %+v", after)
	}
}
