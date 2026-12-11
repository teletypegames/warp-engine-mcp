package admin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git.teletypegames.org/engines/warp-engine-mcp/engine"
	"git.teletypegames.org/engines/warp-engine-mcp/mcptool"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func loadSpec(t *testing.T) *Spec {
	t.Helper()
	data, err := os.ReadFile("testdata/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	spec, err := ParseSpec(data)
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

func byName(tools []mcptool.Tool) map[string]mcptool.Tool {
	m := map[string]mcptool.Tool{}
	for _, t := range tools {
		m[t.Def.Name] = t
	}
	return m
}

func call(t *testing.T, tool mcptool.Tool, args string) (*mcp.CallToolResult, string) {
	t.Helper()
	res, err := tool.Handler(context.Background(), &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Arguments: json.RawMessage(args)}})
	if err != nil {
		t.Fatalf("%s: protocol error %v", tool.Def.Name, err)
	}
	return res, res.Content[0].(*mcp.TextContent).Text
}

func mustTools(t *testing.T, c *engine.Client, spec *Spec, opt Options) []mcptool.Tool {
	t.Helper()
	tools, err := Tools(c, spec, "http://x", opt)
	if err != nil {
		t.Fatal(err)
	}
	return tools
}

func TestToolsCoverEveryOperation(t *testing.T) {
	spec := loadSpec(t)
	tools, err := Tools(&engine.Client{BaseURL: "http://x"}, spec, "http://x/api/admin/v2", Options{AllowTokens: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) != len(spec.Operations()) {
		t.Fatalf("got %d tools for %d operations", len(tools), len(spec.Operations()))
	}
	m := byName(tools)

	upload := m["software_image_upload"].Def
	props := upload.InputSchema.(mcptool.Object)["properties"].(mcptool.Object)
	file := props["file"].(mcptool.Object)
	if file["type"] != "string" || !strings.Contains(file["description"].(string), "local file") {
		t.Errorf("file field: %v", file)
	}
	if _, ok := props["softwareId"]; !ok {
		t.Error("softwareId path parameter missing")
	}

	del := m["software_delete"].Def.Annotations
	if !*del.DestructiveHint || del.ReadOnlyHint || !del.IdempotentHint {
		t.Errorf("software_delete hints: %+v", del)
	}
	if !m["software_list"].Def.Annotations.ReadOnlyHint {
		t.Error("software_list is not read-only")
	}
	req := m["software_create"].Def.InputSchema.(mcptool.Object)["required"].([]string)
	if strings.Join(req, ",") != "name,platform,title" {
		t.Errorf("software_create required: %v", req)
	}
}

func TestOptionsFilterByScope(t *testing.T) {
	spec := loadSpec(t)
	c := &engine.Client{BaseURL: "http://x"}
	tools, err := Tools(c, spec, "http://x", Options{Scopes: []string{"admin:read"}})
	if err != nil {
		t.Fatal(err)
	}
	m := byName(tools)
	for _, want := range []string{"software_list", WhoAmI} {
		if _, ok := m[want]; !ok {
			t.Errorf("%s missing", want)
		}
	}
	for _, not := range []string{"software_create", "application_token_list"} {
		if _, ok := m[not]; ok {
			t.Errorf("%s offered to a read token", not)
		}
	}

	m = byName(mustTools(t, c, spec, Options{}))
	if _, ok := m["application_token_create"]; ok {
		t.Error("token operations offered without AllowTokens")
	}
	m = byName(mustTools(t, c, spec, Options{AllowTokens: true}))
	if _, ok := m["application_token_rotate"]; !ok {
		t.Error("AllowTokens left out application_token_rotate")
	}

	ro, _ := Tools(c, spec, "http://x", Options{ReadOnly: true})
	for _, tool := range ro {
		if !tool.Def.Annotations.ReadOnlyHint {
			t.Errorf("read-only offers %s", tool.Def.Name)
		}
	}
}

type seen struct {
	method, path, query, ctype, auth string
	body                             []byte
}

func fake(t *testing.T, status int, answer string) (*engine.Client, *seen) {
	t.Helper()
	s := &seen{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.method, s.path, s.query = r.Method, r.URL.Path, r.URL.RawQuery
		s.ctype, s.auth = r.Header.Get("Content-Type"), r.Header.Get("Authorization")
		s.body, _ = io.ReadAll(r.Body)
		if answer != "" {
			w.Header().Set("Content-Type", "application/json")
		}
		w.WriteHeader(status)
		io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	return &engine.Client{BaseURL: srv.URL, Token: "tok"}, s
}

func TestCallSplitsPathQueryAndBody(t *testing.T) {
	c, s := fake(t, 200, `{"data":{"id":27}}`)
	tools, _ := Tools(c, loadSpec(t), c.BaseURL+"/api/admin/v2", Options{})
	m := byName(tools)

	res, text := call(t, m["software_update"], `{"id":27,"title":"New","category":null}`)
	if res.IsError {
		t.Fatal(text)
	}
	if s.method != "PATCH" || s.path != "/api/admin/v2/softwares/27" || s.auth != "Bearer tok" {
		t.Errorf("sent %s %s auth %q", s.method, s.path, s.auth)
	}
	var body map[string]any
	if err := json.Unmarshal(s.body, &body); err != nil || body["title"] != "New" {
		t.Errorf("body %s", s.body)
	}
	if v, ok := body["category"]; !ok || v != nil {
		t.Errorf("null category not sent: %s", s.body)
	}

	call(t, m["software_list"], `{"platform":"c64","page":2,"highlighted":true}`)
	if s.method != "GET" || s.path != "/api/admin/v2/softwares" || s.query != "highlighted=true&page=2&platform=c64" || len(s.body) != 0 {
		t.Errorf("list sent %s %s ? %s body %q", s.method, s.path, s.query, s.body)
	}
}

func TestCallChecksArguments(t *testing.T) {
	c, _ := fake(t, 200, `{}`)
	tools, _ := Tools(c, loadSpec(t), c.BaseURL, Options{})
	m := byName(tools)
	if res, text := call(t, m["software_get"], `{}`); !res.IsError || !strings.Contains(text, "id is required") {
		t.Errorf("missing id: %s", text)
	}
	if res, text := call(t, m["software_get"], `{"id":1,"bogus":2}`); !res.IsError || !strings.Contains(text, "bogus") {
		t.Errorf("unknown argument: %s", text)
	}
}

func TestCallReportsServerErrors(t *testing.T) {
	c, _ := fake(t, 422, `{"error":"invalid","details":{"name":["taken"]}}`)
	tools, _ := Tools(c, loadSpec(t), c.BaseURL, Options{})
	res, text := call(t, byName(tools)["software_create"], `{"name":"x","title":"X","platform":"c64"}`)
	if !res.IsError || !strings.Contains(text, `"status": 422`) || !strings.Contains(text, "taken") {
		t.Errorf("error result: %s", text)
	}
}

func TestCallNoContent(t *testing.T) {
	c, s := fake(t, 204, "")
	tools, _ := Tools(c, loadSpec(t), c.BaseURL, Options{})
	res, text := call(t, byName(tools)["file_delete"], `{"path":"old/x.zip"}`)
	if res.IsError || !strings.Contains(text, `"done": true`) {
		t.Errorf("204: %s", text)
	}
	if s.method != "DELETE" || s.query != "path=old%2Fx.zip" {
		t.Errorf("sent %s ? %s", s.method, s.query)
	}
}

func TestCallUploadsLocalFile(t *testing.T) {
	c, s := fake(t, 201, `{"data":{"id":5}}`)
	tools, _ := Tools(c, loadSpec(t), c.BaseURL, Options{})
	file := filepath.Join(t.TempDir(), "box.png")
	os.WriteFile(file, []byte("PNGDATA"), 0o644)

	args, _ := json.Marshal(map[string]any{"softwareId": 27, "file": file, "isDefault": true})
	res, text := call(t, byName(tools)["software_image_upload"], string(args))
	if res.IsError {
		t.Fatal(text)
	}
	if s.path != "/softwares/27/images/upload" || !strings.HasPrefix(s.ctype, "multipart/form-data") {
		t.Fatalf("sent %s as %s", s.path, s.ctype)
	}
	for _, want := range []string{`name="file"; filename="box.png"`, "PNGDATA", `name="isDefault"`, "true"} {
		if !strings.Contains(string(s.body), want) {
			t.Errorf("multipart body lacks %q", want)
		}
	}

	res, text = call(t, byName(tools)["software_image_upload"], `{"softwareId":27,"file":"/no/such/file.png"}`)
	if !res.IsError || !strings.Contains(text, "file.png") {
		t.Errorf("missing file: %s", text)
	}
}

// TestTestdataIsAdminAPIv2 keeps the fixture on the WarpEngine 6 Admin API:
// version 2 and none of the resource names it renamed.
func TestTestdataIsAdminAPIv2(t *testing.T) {
	spec := loadSpec(t)
	if spec.Info.APIVersion != 2 {
		t.Errorf("x-api-version %d, want 2: refresh testdata/openapi.json from a WarpEngine 6 server", spec.Info.APIVersion)
	}
	for _, op := range spec.Operations() {
		for _, old := range []string{"pipeline_", "outlet_", "external_link_", "fork_link_", "store_client_", "local_component_", "local_operation_"} {
			if strings.HasPrefix(op.OperationID, old) {
				t.Errorf("%s is a v1 name", op.OperationID)
			}
		}
	}
}

func TestCallSendsNamedTags(t *testing.T) {
	c, s := fake(t, 200, `{"data":{"id":27,"tags":{"origin":"adaptation"}}}`)
	tools, _ := Tools(c, loadSpec(t), c.BaseURL+"/api/admin/v2", Options{})
	m := byName(tools)

	schema, _ := json.Marshal(m["software_update"].Def.InputSchema)
	if !strings.Contains(string(schema), `"tags"`) {
		t.Errorf("software_update has no tags: %s", schema)
	}
	res, text := call(t, m["software_update"], `{"id":27,"tags":{"origin":"adaptation","content":null}}`)
	if res.IsError {
		t.Fatal(text)
	}
	var body struct {
		Tags map[string]*string `json:"tags"`
	}
	if err := json.Unmarshal(s.body, &body); err != nil || body.Tags["origin"] == nil || *body.Tags["origin"] != "adaptation" {
		t.Errorf("body %s", s.body)
	}
	if v, ok := body.Tags["content"]; !ok || v != nil {
		t.Errorf("null tag not sent: %s", s.body)
	}

	call(t, m["software_list"], `{"tag":"origin:adaptation,content:none"}`)
	if s.query != "tag=origin%3Aadaptation%2Ccontent%3Anone" {
		t.Errorf("list sent ? %s", s.query)
	}
}
