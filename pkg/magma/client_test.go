package magma

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestPollReusesLoginAndHonorsRetryAfter(t *testing.T) {
	var logins, fetches atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/login/stakeholder":
			logins.Add(1)
			if r.Method != http.MethodPost || r.URL.Query().Get("app_id") != "fixture" || r.URL.Query().Get("secret_key") != "fixture-secret" {
				t.Error("invalid stakeholder login request")
			}
			fmt.Fprint(w, `{"token":"fixture-token"}`)
		case "/api/v2/volcano/list":
			if r.Header.Get("Authorization") != "Bearer fixture-token" {
				t.Error("missing bearer token")
			}
			if fetches.Add(1) == 2 {
				w.Header().Set("Retry-After", "120")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			fmt.Fprint(w, `[{"ga_code":"X","ga_nama_gapi":"Gunung Uji","ga_lat_gapi":-8.1,"ga_lon_gapi":112.9}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := NewClient(server.URL, "fixture", "fixture-secret")
	items, _, err := client.FetchHazardFeed(context.Background(), "volcanoes")
	if err != nil || len(items) != 1 || items[0].ID != "X" {
		t.Fatalf("items=%+v err=%v", items, err)
	}
	for i := 0; i < 2; i++ {
		if _, _, err := client.FetchHazardFeed(context.Background(), "volcanoes"); err == nil {
			t.Fatal("expected poll failure")
		}
	}
	if logins.Load() != 1 || fetches.Load() != 2 {
		t.Fatalf("logins=%d fetches=%d", logins.Load(), fetches.Load())
	}
}

func TestNormalizeEvents(t *testing.T) {
	earthquake, err := normalize("earthquakes", []byte(`{"success":true,"data":{"id":"e","judul":"Gempa","local_datetime":"2026-11-02 07:53:11","time_zone":"WIB","latitude":-7.08,"longitude":130.07,"berpotensi_tsunami":false}}`))
	if err != nil {
		t.Fatal(err)
	}
	e := earthquake[0]
	if e.OccurredAt == nil || e.OccurredAt.Hour() != 0 || e.Tsunami == nil || *e.Tsunami || e.Lat == nil {
		t.Fatalf("bad earthquake: %+v", e)
	}
	movement, err := normalize("ground-movements", []byte(`{"success":true,"data":{"laporan":{"id":"g","judul":"Gerakan tanah","peta":null}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if movement[0].Lat != nil || movement[0].Lng != nil || movement[0].Tsunami != nil {
		t.Fatalf("unexpected values: %+v", movement[0])
	}
}
