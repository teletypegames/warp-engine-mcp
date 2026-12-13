package engine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"git.teletypegames.org/libs/ttg-go/wecp"
)

func serviceFrom(t *testing.T, file string) *wecp.Service {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", file))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/service" {
			t.Errorf("path %s", r.URL.Path)
		}
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	svc, err := c.Service(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestServiceIsReadByWecp(t *testing.T) {
	svc := serviceFrom(t, "service_api9.json")
	if svc.API.Version != 9 || len(svc.Feeds) != 8 || svc.Feeds[0].Capabilities[0] != wecp.CapabilityDynamic || len(svc.Raw) == 0 {
		t.Fatalf("api %d, %d feeds: %+v", svc.API.Version, len(svc.Feeds), svc.Feeds)
	}
}
