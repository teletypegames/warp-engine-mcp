package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"git.teletypegames.org/engines/warp-engine-mcp/engine"
	"git.teletypegames.org/engines/warp-engine-mcp/mcptool"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// WhoAmI is the operationId of the Admin API call that describes the token.
const WhoAmI = "admin_whoami"

// TokensScope is the scope of the operations that manage application tokens.
const TokensScope = "admin:tokens"

// maxRefDepth bounds how deep [resolve] follows $ref chains.
const maxRefDepth = 8

// Options choose which operations [Tools] offers.
type Options struct {
	// Scopes are the scopes of the token; an operation that needs another
	// one is left out. Nil offers every operation.
	Scopes []string
	// ReadOnly leaves out everything but GET.
	ReadOnly bool
	// AllowTokens offers the operations that need [TokensScope]. They are
	// left out by default: creating or rotating a token puts a fresh plain
	// token into the model's context, its transcript and its logs.
	AllowTokens bool
}

// Allows reports whether op passes the options.
func (o Options) Allows(op *Operation) bool {
	if o.ReadOnly && !op.Read() {
		return false
	}
	if !o.AllowTokens && op.RequiredScope == TokensScope {
		return false
	}
	if o.Scopes == nil || op.RequiredScope == "" {
		return true
	}
	return slices.Contains(o.Scopes, op.RequiredScope)
}

type source int

const (
	inPath source = iota
	inQuery
	inBody
	inFile
	inWholeBody
)

type input struct {
	name   string
	source source
}

// Tools turns the operations of spec that opt allows into MCP tools, one an
// operation, named by its operationId. A call is sent to base (the Admin API
// address) through c: path parameters fill the path, query parameters the
// query string, and the rest is the body. A multipart operation takes a
// local file path for each file field and uploads that file.
func Tools(c *engine.Client, spec *Spec, base string, opt Options) ([]mcptool.Tool, error) {
	var tools []mcptool.Tool
	for _, op := range spec.Operations() {
		if !opt.Allows(op) {
			continue
		}
		t, err := tool(c, spec, base, op)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", op.OperationID, err)
		}
		tools = append(tools, t)
	}
	return tools, nil
}

func tool(c *engine.Client, spec *Spec, base string, op *Operation) (mcptool.Tool, error) {
	props := mcptool.Object{}
	var required []string
	var inputs []input
	add := func(name string, src source, schema mcptool.Object, req bool) {
		if _, dup := props[name]; dup {
			return
		}
		props[name] = schema
		inputs = append(inputs, input{name, src})
		if req {
			required = append(required, name)
		}
	}

	for _, p := range op.Parameters {
		schema, err := spec.schemaMap(p.Schema)
		if err != nil {
			return mcptool.Tool{}, fmt.Errorf("parameter %s: %w", p.Name, err)
		}
		if p.Description != "" {
			if _, ok := schema["description"]; !ok {
				schema["description"] = p.Description
			}
		}
		switch p.In {
		case "path":
			add(p.Name, inPath, schema, true)
		case "query":
			add(p.Name, inQuery, schema, p.Required)
		}
	}

	if raw, ok := op.BodySchema(); ok {
		body, err := spec.schemaMap(raw)
		if err != nil {
			return mcptool.Tool{}, fmt.Errorf("body: %w", err)
		}
		bodyProps, _ := body["properties"].(map[string]any)
		if bodyProps == nil {
			add("body", inWholeBody, body, op.RequestBody.Required)
		} else {
			bodyRequired := map[string]bool{}
			if list, ok := body["required"].([]any); ok {
				for _, r := range list {
					if s, ok := r.(string); ok {
						bodyRequired[s] = true
					}
				}
			}
			names := make([]string, 0, len(bodyProps))
			for n := range bodyProps {
				names = append(names, n)
			}
			sort.Strings(names)
			for _, n := range names {
				schema, _ := bodyProps[n].(map[string]any)
				if schema == nil {
					schema = mcptool.Object{}
				}
				if op.Multipart() && schema["format"] == "binary" {
					desc, _ := schema["description"].(string)
					schema = mcptool.String(strings.TrimSpace("Path of a local file to upload. " + desc))
					add(n, inFile, schema, bodyRequired[n])
					continue
				}
				add(n, inBody, schema, bodyRequired[n])
			}
		}
	}

	def := &mcp.Tool{
		Name:        op.OperationID,
		Title:       op.Summary,
		Description: description(op),
		InputSchema: mcptool.Schema(props, required...),
		Annotations: mcptool.Hints(op.Read(), op.Method == "DELETE", op.Method != "POST"),
	}
	call := &caller{client: c, base: strings.TrimRight(base, "/"), op: op, inputs: inputs, required: required}
	return mcptool.Tool{Def: def, Handler: mcptool.Func(call.run)}, nil
}

func description(op *Operation) string {
	parts := []string{op.Summary}
	if op.Description != "" {
		parts = append(parts, op.Description)
	}
	scope := "any admin token"
	if op.RequiredScope != "" {
		scope = op.RequiredScope
	}
	parts = append(parts, fmt.Sprintf("%s %s; needs %s.", op.Method, op.Path, scope))
	if op.Multipart() {
		parts = append(parts, "File fields take a path on this machine; the file is uploaded.")
	}
	return strings.Join(parts, "\n\n")
}

type caller struct {
	client   *engine.Client
	base     string
	op       *Operation
	inputs   []input
	required []string
}

func (c *caller) run(ctx context.Context, args mcptool.Args) (*mcp.CallToolResult, error) {
	known := map[string]source{}
	for _, in := range c.inputs {
		known[in.name] = in.source
	}
	var unknown []string
	for name := range args {
		if _, ok := known[name]; !ok {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, fmt.Errorf("unknown arguments: %s", strings.Join(unknown, ", "))
	}
	for _, name := range c.required {
		if !args.Has(name) {
			return nil, fmt.Errorf("%s is required", name)
		}
	}

	path := c.op.Path
	query := url.Values{}
	body := map[string]json.RawMessage{}
	files := map[string]string{}
	var whole json.RawMessage
	for _, in := range c.inputs {
		raw, ok := args[in.name]
		if !ok || in.source != inBody && mcptool.IsNull(raw) {
			continue
		}
		switch in.source {
		case inPath:
			v, err := mcptool.Scalar(raw)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", in.name, err)
			}
			path = strings.ReplaceAll(path, "{"+in.name+"}", url.PathEscape(v))
		case inQuery:
			v, err := mcptool.Scalar(raw)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", in.name, err)
			}
			query.Set(in.name, v)
		case inBody:
			body[in.name] = raw
		case inFile:
			v, err := mcptool.Scalar(raw)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", in.name, err)
			}
			files[in.name] = v
		case inWholeBody:
			whole = raw
		}
	}

	req := engine.Request{Method: c.op.Method, URL: c.base + path, Query: query}
	switch {
	case c.op.Multipart():
		data, ctype, err := form(body, files)
		if err != nil {
			return nil, err
		}
		req.Body, req.ContentType = data, ctype
	case whole != nil:
		req.Body, req.ContentType = bytes.NewReader(whole), "application/json"
	case c.op.RequestBody != nil && (len(body) > 0 || c.op.RequestBody.Required):
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		req.Body, req.ContentType = bytes.NewReader(data), "application/json"
	}

	res, err := c.client.Do(ctx, req)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(res.Body)) == 0 {
		return mcptool.JSON(map[string]any{"status": res.Status, "done": true}), nil
	}
	return mcptool.RawJSON(res.Body), nil
}

func form(fields map[string]json.RawMessage, files map[string]string) (io.Reader, string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	names := make([]string, 0, len(fields))
	for n := range fields {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		v, err := mcptool.Scalar(fields[n])
		if err != nil {
			return nil, "", fmt.Errorf("%s: %w", n, err)
		}
		if err := w.WriteField(n, v); err != nil {
			return nil, "", err
		}
	}
	for field, p := range files {
		if strings.HasPrefix(p, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, "", err
			}
			p = filepath.Join(home, p[2:])
		}
		f, err := os.Open(p)
		if err != nil {
			return nil, "", fmt.Errorf("%s: %w", field, err)
		}
		st, err := f.Stat()
		if err == nil && st.IsDir() {
			err = errors.New("is a directory")
		}
		if err == nil {
			var part io.Writer
			if part, err = w.CreateFormFile(field, filepath.Base(p)); err == nil {
				_, err = io.Copy(part, f)
			}
		}
		f.Close()
		if err != nil {
			return nil, "", fmt.Errorf("%s: %s: %w", field, p, err)
		}
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return &buf, w.FormDataContentType(), nil
}

func (s *Spec) schemaMap(raw json.RawMessage) (mcptool.Object, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return mcptool.Object{}, nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	r, err := s.resolve(v, 0)
	if err != nil {
		return nil, err
	}
	m, ok := r.(map[string]any)
	if !ok {
		return nil, errors.New("schema is not an object")
	}
	return m, nil
}

func (s *Spec) resolve(v any, depth int) (any, error) {
	switch x := v.(type) {
	case map[string]any:
		if ref, ok := x["$ref"].(string); ok {
			if depth >= maxRefDepth {
				return mcptool.Object{"description": "(nested " + ref + ")"}, nil
			}
			name, found := strings.CutPrefix(ref, "#/components/schemas/")
			raw, ok := s.Components.Schemas[name]
			if !found || !ok {
				return nil, fmt.Errorf("unknown $ref %s", ref)
			}
			var target any
			if err := json.Unmarshal(raw, &target); err != nil {
				return nil, err
			}
			return s.resolve(target, depth+1)
		}
		out := make(map[string]any, len(x))
		for k, e := range x {
			r, err := s.resolve(e, depth)
			if err != nil {
				return nil, err
			}
			out[k] = r
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			r, err := s.resolve(e, depth)
			if err != nil {
				return nil, err
			}
			out[i] = r
		}
		return out, nil
	}
	return v, nil
}
