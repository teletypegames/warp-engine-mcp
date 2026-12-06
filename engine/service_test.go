package engine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func serviceFrom(t *testing.T, file string) *Service {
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

func TestServiceApi8Feeds(t *testing.T) {
	svc := serviceFrom(t, "service_api8.json")
	if svc.API.Version != 8 || len(svc.Feeds) != 6 {
		t.Fatalf("api %d, %d feeds", svc.API.Version, len(svc.Feeds))
	}
	want := Feed{Key: "wecp", Type: "wecp", Capabilities: []string{}, Platforms: []string{}}
	if !reflect.DeepEqual(svc.Feeds[0], want) {
		t.Errorf("wecp = %+v (an api 8 version is not read)", svc.Feeds[0])
	}
	for _, f := range svc.Feeds {
		if len(f.Capabilities) != 0 || f.Version != nil || f.Audience != "" {
			t.Errorf("api 8 feed %s = %+v", f.Key, f)
		}
	}
	if svc.Feeds[1].Type != "directory" || !reflect.DeepEqual(svc.Feeds[1].Platforms, []string{"c64"}) {
		t.Errorf("c64 = %+v", svc.Feeds[1])
	}
}

func TestServiceApi9Feeds(t *testing.T) {
	svc := serviceFrom(t, "service_api9.json")
	if svc.API.Version != 9 || len(svc.Feeds) != 8 {
		t.Fatalf("api %d, %d feeds", svc.API.Version, len(svc.Feeds))
	}
	nine, two, one := 9, 2, 1
	want := map[string]Feed{
		"wecp":         {Key: "wecp", Type: "wecp", Audience: "public", Capabilities: []string{CapabilityDynamic}, Version: &nine, Platforms: []string{}},
		"c64":          {Key: "c64", Type: "directory", Audience: "public", Capabilities: []string{CapabilityStatic}, Version: &two, Platforms: []string{"c64"}},
		"forks":        {Key: "forks", Type: "forks", Audience: "public", Capabilities: []string{CapabilityDynamic, CapabilityPushing, CapabilityReceiving}, Version: &one, Platforms: []string{}},
		"activity_pub": {Key: "activity_pub", Type: "activity_pub", Audience: "public", Capabilities: []string{CapabilityDynamic, CapabilityPushing, CapabilityReceiving}, Version: &one, Platforms: []string{}},
	}
	for _, f := range svc.Feeds {
		if w, ok := want[f.Key]; ok && !reflect.DeepEqual(f, w) {
			t.Errorf("%s = %+v, want %+v", f.Key, f, w)
		}
	}
}

func TestReadFeedsIsTolerant(t *testing.T) {
	got := ReadFeeds([]byte(`{"feeds":[{"key":"x","type":"y","capabilities":"dynamic","version":"2","platforms":["c64",1]},"junk"]}`), 9)
	want := []Feed{{Key: "x", Type: "y", Capabilities: []string{}, Platforms: []string{"c64"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
	if got := ReadFeeds([]byte(`{"feeds":"none"}`), 9); got != nil {
		t.Errorf("feeds not a list: %+v", got)
	}
}
