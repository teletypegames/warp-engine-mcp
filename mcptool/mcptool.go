package mcptool

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"git.teletypegames.org/engines/warp-engine-mcp/engine"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Tool is one MCP tool: its definition and the function that runs it.
type Tool struct {
	// Def is what tools/list shows: name, description, input schema, hints.
	Def *mcp.Tool
	// Handler runs a tools/call of Def.
	Handler mcp.ToolHandler
}

// Object is a JSON Schema object: a map that marshals to the schema as is.
type Object = map[string]any

// Schema returns the input schema of a tool taking props, of which the names
// in required must be given. No other argument is accepted.
func Schema(props Object, required ...string) Object {
	s := Object{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		sort.Strings(required)
		s["required"] = required
	}
	return s
}

// String is a string property with description.
func String(description string) Object {
	return Object{"type": "string", "description": description}
}

// Integer is an integer property with description and a minimum.
func Integer(description string, minimum int) Object {
	return Object{"type": "integer", "description": description, "minimum": minimum}
}

// Boolean is a boolean property with description.
func Boolean(description string) Object {
	return Object{"type": "boolean", "description": description}
}

// Enum is a string property that takes one of values.
func Enum(description string, values ...string) Object {
	return Object{"type": "string", "description": description, "enum": values}
}

// Hints are the MCP annotations of a tool: read-only, destructive,
// idempotent. Every tool here talks to one known server, so none is open-world.
func Hints(readOnly, destructive, idempotent bool) *mcp.ToolAnnotations {
	closed := false
	return &mcp.ToolAnnotations{
		ReadOnlyHint:    readOnly,
		DestructiveHint: &destructive,
		IdempotentHint:  idempotent,
		OpenWorldHint:   &closed,
	}
}

// Args are the arguments of a call, by name, still as JSON.
type Args map[string]json.RawMessage

// ParseArgs decodes the arguments of req. Missing arguments give an empty
// Args; anything but a JSON object is an error. A null argument is kept: a
// body field set to null clears that field on the server.
func ParseArgs(req *mcp.CallToolRequest) (Args, error) {
	args := Args{}
	if req == nil || req.Params == nil || len(bytes.TrimSpace(req.Params.Arguments)) == 0 {
		return args, nil
	}
	if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
		return nil, fmt.Errorf("arguments are not a JSON object: %w", err)
	}
	return args, nil
}

// Has reports whether name was given and is not null.
func (a Args) Has(name string) bool {
	raw, ok := a[name]
	return ok && !IsNull(raw)
}

// IsNull reports whether raw is the JSON null.
func IsNull(raw json.RawMessage) bool {
	return string(bytes.TrimSpace(raw)) == "null"
}

// String returns argument name as a string, or "" when it is missing. A
// number or a boolean comes back in its JSON spelling.
func (a Args) String(name string) (string, error) {
	if !a.Has(name) {
		return "", nil
	}
	return Scalar(a[name])
}

// Bool returns argument name as a boolean, or false when it is missing.
func (a Args) Bool(name string) (bool, error) {
	raw := a[name]
	if !a.Has(name) {
		return false, nil
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err != nil {
		return false, fmt.Errorf("%s: want true or false", name)
	}
	return b, nil
}

// Int returns argument name as an integer, or def when it is missing.
func (a Args) Int(name string, def int) (int, error) {
	raw := a[name]
	if !a.Has(name) {
		return def, nil
	}
	var n int
	if err := json.Unmarshal(raw, &n); err != nil {
		s, serr := Scalar(raw)
		if serr != nil {
			return 0, fmt.Errorf("%s: want an integer", name)
		}
		if n, err = strconv.Atoi(s); err != nil {
			return 0, fmt.Errorf("%s: want an integer", name)
		}
	}
	return n, nil
}

// Scalar spells a JSON string, number or boolean the way a URL query or a
// form field carries it: a string unquoted, the rest as written. An array is
// joined with commas. Objects are refused.
func Scalar(raw json.RawMessage) (string, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return "", nil
	}
	switch raw[0] {
	case '"':
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", err
		}
		return s, nil
	case '[':
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return "", err
		}
		parts := make([]string, 0, len(items))
		for _, it := range items {
			s, err := Scalar(it)
			if err != nil {
				return "", err
			}
			parts = append(parts, s)
		}
		return strings.Join(parts, ","), nil
	case '{':
		return "", errors.New("an object cannot be sent as a single value")
	}
	return string(raw), nil
}

// JSON is a successful result carrying v as indented JSON text.
func JSON(v any) *mcp.CallToolResult {
	text, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return Error(err)
	}
	return Text(string(text))
}

// RawJSON is a successful result carrying the JSON body as the server sent
// it, keys in its order, indented when it parses.
func RawJSON(body []byte) *mcp.CallToolResult {
	var out bytes.Buffer
	if err := json.Indent(&out, body, "", "  "); err != nil {
		return Text(string(body))
	}
	return Text(out.String())
}

// Text is a successful result carrying s.
func Text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}

// Error is a failed result whose text the model reads. An [*engine.HTTPError]
// shows its status and the server's JSON answer, so the model can correct
// the call.
func Error(err error) *mcp.CallToolResult {
	var he *engine.HTTPError
	if errors.As(err, &he) {
		out := map[string]any{"status": he.Status, "request": he.Method + " " + he.URL}
		var body any
		if json.Unmarshal(he.Body, &body) == nil {
			out["response"] = body
		} else if s := strings.TrimSpace(string(he.Body)); s != "" {
			out["response"] = s
		}
		text, _ := json.MarshalIndent(out, "", "  ")
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: string(text)}}}
	}
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
}

// Func adapts f to an [mcp.ToolHandler]: f gets the parsed arguments, and an
// error it returns becomes an [Error] result instead of a protocol error.
func Func(f func(ctx context.Context, args Args) (*mcp.CallToolResult, error)) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, err := ParseArgs(req)
		if err != nil {
			return Error(err), nil
		}
		res, err := f(ctx, args)
		if err != nil {
			return Error(err), nil
		}
		return res, nil
	}
}
