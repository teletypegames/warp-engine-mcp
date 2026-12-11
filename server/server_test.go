package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const page = `{"api":5,"page":%d,"perPage":1,"total":2,"totalPages":2,"nextPage":%s,"softwares":[%s]}`

const entry = `{"software":{"id":%d,"name":%q,"title":"T","platform":"c64","status":"released","category":null,"externalLinks":[]},
 "releases":[{"id":1,"version":"1.0.0","channel":"stable","assets":[{"kind":"cartridge","path":"/file/x/1.0.0/x.prg"}]}],
 "latestRelease":{"id":1,"version":"1.0.0","channel":"stable","assets":[{"kind":"cartridge","path":"/file/x/1.0.0/x.prg"}]},
 "webPlayableRelease":null,"totalDownloads":3}`

// adminPrefix is the path of the Admin API in spec, the first server URL of
// the document (/api/admin/v2 for WarpEngine 6).
func adminPrefix(t *testing.T, spec []byte) string {
	t.Helper()
	var doc struct {
		Servers []struct {
			URL string `json:"url"`
		} `json:"servers"`
	}
	if err := json.Unmarshal(spec, &doc); err != nil || len(doc.Servers) == 0 {
		t.Fatalf("testdata has no server URL: %v", err)
	}
	u, err := url.Parse(doc.Servers[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	return u.Path
}

func fakeEngine(t *testing.T, admin bool) *httptest.Server {
	t.Helper()
	spec, err := os.ReadFile(filepath.Join("..", "admin", "testdata", "openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	prefix := adminPrefix(t, spec)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/service", func(w http.ResponseWriter, r *http.Request) {
		adminBlock := "null"
		if admin {
			adminBlock = fmt.Sprintf(`{"version":2,"url":"https://inner.invalid%[1]s","openapiUrl":"https://inner.invalid%[1]s/openapi.json","mcpUrl":null,"schemes":["bearer"]}`, prefix)
		}
		fmt.Fprintf(w, `{"engine":"warp_engine","version":"9.9.9","api":{"version":6,"catalog":{"pageSize":48,"maxPageSize":200}},"admin":%s,"feeds":[{"key":"wecp","type":"wecp","platforms":[],"version":6}]}`, adminBlock)
	})
	mux.HandleFunc("/api/software", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "2" {
			fmt.Fprintf(w, page, 2, "null", fmt.Sprintf(entry, 2, "wanted"))
			return
		}
		fmt.Fprintf(w, page, 1, "2", fmt.Sprintf(entry, 1, "wanted-not"))
	})
	mux.HandleFunc("/api/download", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="x.prg"`)
		io.WriteString(w, "PRG:"+r.URL.Query().Get("path"))
	})
	mux.HandleFunc(prefix+"/openapi.json", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(401)
			return
		}
		w.Write(spec)
	})
	mux.HandleFunc(prefix+"/me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer read-token" {
			w.WriteHeader(401)
			io.WriteString(w, `{"error":"unauthorized"}`)
			return
		}
		io.WriteString(w, `{"data":{"label":"ci","scopes":["admin:read"],"resources":[],"readOnly":false}}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func connect(t *testing.T, s *Server) *mcp.ClientSession {
	t.Helper()
	ct, st := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := s.MCP.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func toolNames(t *testing.T, cs *mcp.ClientSession) map[string]bool {
	t.Helper()
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range res.Tools {
		names[tool.Name] = true
	}
	return names
}

func text(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return res.Content[0].(*mcp.TextContent).Text, res.IsError
}

func TestCatalogOnlyWithoutToken(t *testing.T) {
	srv := fakeEngine(t, true)
	s, err := New(context.Background(), Config{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	names := toolNames(t, connect(t, s))
	if !names["catalog_search"] || names["software_list"] {
		t.Errorf("tools: %v", names)
	}
}

func TestAdminToolsFollowScopes(t *testing.T) {
	srv := fakeEngine(t, true)
	s, err := New(context.Background(), Config{URL: srv.URL, Token: "read-token"})
	if err != nil {
		t.Fatal(err)
	}
	if s.Admin == nil || !strings.HasPrefix(s.Admin.Base, srv.URL) {
		t.Fatalf("admin not loaded on the configured host: %+v", s.Admin)
	}
	names := toolNames(t, connect(t, s))
	if !names["software_list"] || !names["admin_whoami"] || names["software_create"] {
		t.Errorf("read token tools: %v", names)
	}

	s, err = New(context.Background(), Config{URL: srv.URL, Token: "read-token", NoAdmin: true})
	if err != nil || s.Admin != nil {
		t.Errorf("NoAdmin still loaded the Admin API: %v", err)
	}
}

func TestBadTokenKeepsCatalog(t *testing.T) {
	srv := fakeEngine(t, true)
	s, err := New(context.Background(), Config{URL: srv.URL, Token: "wrong"})
	if err != nil {
		t.Fatal(err)
	}
	if s.Admin != nil || len(s.Tools) == 0 {
		t.Errorf("admin %v, tools %d", s.Admin, len(s.Tools))
	}
}

func TestNotAnEngine(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	if _, err := New(context.Background(), Config{URL: srv.URL}); err == nil {
		t.Error("a 404 server was taken for an engine")
	}
}

func TestCatalogTools(t *testing.T) {
	srv := fakeEngine(t, false)
	s, err := New(context.Background(), Config{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	cs := connect(t, s)

	out, isErr := text(t, cs, "catalog_service", nil)
	var svc struct {
		Feeds []struct {
			Key          string   `json:"key"`
			Capabilities []string `json:"capabilities"`
			Version      *int     `json:"version"`
		} `json:"feeds"`
	}
	if isErr || json.Unmarshal([]byte(out), &svc) != nil || len(svc.Feeds) != 1 || svc.Feeds[0].Capabilities == nil || svc.Feeds[0].Version != nil {
		t.Errorf("service feeds below api 9: %s", out)
	}

	out, isErr = text(t, cs, "catalog_search", map[string]any{"platform": "c64"})
	if isErr || !strings.Contains(out, `"latestVersion": "1.0.0"`) || strings.Contains(out, `"assets"`) {
		t.Errorf("summary: %s", out)
	}
	if strings.Contains(out, "cartridge") || !strings.Contains(out, `"package"`) {
		t.Errorf("an api 5 kind was not read as package: %s", out)
	}

	out, isErr = text(t, cs, "catalog_software", map[string]any{"name": "wanted"})
	var e struct {
		Software struct{ ID int } `json:"software"`
	}
	if isErr || json.Unmarshal([]byte(out), &e) != nil || e.Software.ID != 2 {
		t.Errorf("find across pages: %s", out)
	}
	if strings.Contains(out, "cartridge") || strings.Contains(out, "externalLinks") || !strings.Contains(out, `"links"`) {
		t.Errorf("an api 5 entry was not brought to api 6: %s", out)
	}
	if out, isErr = text(t, cs, "catalog_software", map[string]any{"name": "nope"}); !isErr {
		t.Errorf("missing title: %s", out)
	}

	dir := t.TempDir()
	out, isErr = text(t, cs, "catalog_download", map[string]any{"path": "/file/x/1.0.0/x.prg", "dest": dir})
	got, _ := os.ReadFile(filepath.Join(dir, "x.prg"))
	if isErr || string(got) != "PRG:/file/x/1.0.0/x.prg" {
		t.Errorf("download: %s, file %q", out, got)
	}
	if out, isErr = text(t, cs, "catalog_download", map[string]any{"path": "/file/x/1.0.0/x.prg", "dest": dir}); !isErr || !strings.Contains(out, "overwrite") {
		t.Errorf("second download overwrote: %s", out)
	}
}

func TestBinaryOverStdio(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	srv := fakeEngine(t, false)
	bin := filepath.Join(t.TempDir(), "warp-engine-mcp")
	if out, err := exec.Command("go", "build", "-o", bin, "..").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "WARP_ENGINE_URL="+srv.URL, "WARP_ENGINE_TOKEN=")
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).
		Connect(context.Background(), &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	if !toolNames(t, cs)["catalog_vocabulary"] {
		t.Error("catalog_vocabulary missing over stdio")
	}
}

func TestCatalogTags(t *testing.T) {
	queries := map[string]url.Values{}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/service", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"engine":"warp_engine","version":"11.6.0","api":{"version":11,"catalog":{"pageSize":48,"maxPageSize":200}},"admin":null,"feeds":[]}`)
	})
	mux.HandleFunc("/api/software", func(w http.ResponseWriter, r *http.Request) {
		queries[r.URL.Path] = r.URL.Query()
		io.WriteString(w, `{"api":11,"page":1,"perPage":20,"total":1,"totalPages":1,"nextPage":null,"softwares":[
		 {"software":{"id":1,"name":"x","title":"X","platform":"c64","status":"released","category":null,"tags":{"origin":"adaptation","content":"ai_assisted"}},
		  "releases":[],"latestRelease":null,"webPlayableRelease":null,"totalDownloads":0}]}`)
	})
	mux.HandleFunc("/api/software/facets", func(w http.ResponseWriter, r *http.Request) {
		queries[r.URL.Path] = r.URL.Query()
		io.WriteString(w, `{"tags":{"origin":{"original":3,"":2}}}`)
	})
	mux.HandleFunc("/api/software/vocabulary", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"statuses":[],"categories":[],"tags":[{"key":"origin","label":"Origin","values":[{"key":"adaptation","label":"Adaptation","badgeLabel":"ADAPT","count":1}]}]}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	s, err := New(context.Background(), Config{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	cs := connect(t, s)

	out, isErr := text(t, cs, "catalog_search", map[string]any{"tags": map[string]any{"origin": []string{"original", "adaptation"}, "content": ""}})
	q := queries["/api/software"]
	if isErr || q.Get("tag[origin]") != "original,adaptation" || q.Get("tag[content]") != "none" {
		t.Errorf("search tags: %s, query %v", out, q)
	}
	if !strings.Contains(out, `"origin": "adaptation"`) || !strings.Contains(out, `"content": "ai_assisted"`) {
		t.Errorf("summary without tags: %s", out)
	}

	out, isErr = text(t, cs, "catalog_facets", map[string]any{"tags": []string{"origin:adaptation", "content:none"}})
	q = queries["/api/software/facets"]
	if isErr || q.Get("tag[origin]") != "adaptation" || q.Get("tag[content]") != "none" || !strings.Contains(out, `"original"`) {
		t.Errorf("facets tags: %s, query %v", out, q)
	}

	if out, isErr = text(t, cs, "catalog_search", map[string]any{"tags": []string{"origin"}}); !isErr || !strings.Contains(out, "tag:value") {
		t.Errorf("a tag without a value was taken: %s", out)
	}

	if out, isErr = text(t, cs, "catalog_vocabulary", nil); isErr || !strings.Contains(out, `"badgeLabel"`) {
		t.Errorf("vocabulary tags: %s", out)
	}
}
