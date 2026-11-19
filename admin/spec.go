package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
)

// Spec is the part of the Admin API's OpenAPI 3.1 document this package reads.
type Spec struct {
	// OpenAPI is the document version, "3.1.0".
	OpenAPI string `json:"openapi"`
	// Info holds the title and the versions.
	Info struct {
		Title      string `json:"title"`
		Version    string `json:"version"`
		APIVersion int    `json:"x-api-version"`
	} `json:"info"`
	// Servers are the base addresses; the first one is used.
	Servers []struct {
		URL string `json:"url"`
	} `json:"servers"`
	// Paths maps a path template to its operations by lower-case verb.
	Paths map[string]map[string]*Operation `json:"paths"`
	// Components holds the named schemas that $ref points at.
	Components struct {
		Schemas map[string]json.RawMessage `json:"schemas"`
	} `json:"components"`
}

// Operation is one operation of the [Spec]. Method and Path are filled by
// [Spec.Operations].
type Operation struct {
	// Method is the upper-case HTTP verb.
	Method string `json:"-"`
	// Path is the path template under the server URL: "/softwares/{id}".
	Path string `json:"-"`
	// OperationID is the tool name the engine gives it: "software_list".
	OperationID string `json:"operationId"`
	// Summary is one line on what it does.
	Summary string `json:"summary"`
	// Description says more, or is empty.
	Description string `json:"description"`
	// Tags name the resource it belongs to.
	Tags []string `json:"tags"`
	// RequiredScope is the token scope it needs, or "" for any admin token.
	RequiredScope string `json:"x-required-scope"`
	// Parameters are the path and query parameters.
	Parameters []Parameter `json:"parameters"`
	// RequestBody is the body it takes, or nil.
	RequestBody *RequestBody `json:"requestBody"`
}

// Parameter is a path or query parameter of an [Operation].
type Parameter struct {
	// Name is the parameter name.
	Name string `json:"name"`
	// In is "path" or "query".
	In string `json:"in"`
	// Required says whether a call must give it; path parameters always must.
	Required bool `json:"required"`
	// Description says what it is, when the schema does not.
	Description string `json:"description"`
	// Schema is its JSON Schema.
	Schema json.RawMessage `json:"schema"`
}

// RequestBody is the body of an [Operation]: JSON or multipart form data.
type RequestBody struct {
	// Required says whether a call must send a body.
	Required bool `json:"required"`
	// Content maps a media type to its schema.
	Content map[string]struct {
		Schema json.RawMessage `json:"schema"`
	} `json:"content"`
}

// ParseSpec decodes an OpenAPI document.
func ParseSpec(data []byte) (*Spec, error) {
	var s Spec
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("OpenAPI document: %w", err)
	}
	if !strings.HasPrefix(s.OpenAPI, "3.") {
		return nil, fmt.Errorf("OpenAPI document: version %q, want 3.x", s.OpenAPI)
	}
	return &s, nil
}

// ServerURL is the first server address of the document, or "".
func (s *Spec) ServerURL() string {
	if len(s.Servers) == 0 {
		return ""
	}
	return strings.TrimRight(s.Servers[0].URL, "/")
}

// Operations lists every operation with an operationId, sorted by it, with
// Method and Path filled in.
func (s *Spec) Operations() []*Operation {
	var ops []*Operation
	for path, verbs := range s.Paths {
		for verb, op := range verbs {
			m := strings.ToUpper(verb)
			if op == nil || op.OperationID == "" || !isMethod(m) {
				continue
			}
			op.Method, op.Path = m, path
			ops = append(ops, op)
		}
	}
	sort.Slice(ops, func(i, j int) bool { return ops[i].OperationID < ops[j].OperationID })
	return ops
}

// Find returns the operation called id, or nil.
func (s *Spec) Find(id string) *Operation {
	for _, op := range s.Operations() {
		if op.OperationID == id {
			return op
		}
	}
	return nil
}

// Read reports whether the operation only reads: a GET.
func (o *Operation) Read() bool { return o.Method == http.MethodGet }

// Multipart reports whether its body is multipart form data.
func (o *Operation) Multipart() bool {
	if o.RequestBody == nil {
		return false
	}
	_, json := o.RequestBody.Content["application/json"]
	_, form := o.RequestBody.Content["multipart/form-data"]
	return form && !json
}

// BodySchema returns the schema of its body and whether it has one: the JSON
// one, or the multipart one when that is all it takes.
func (o *Operation) BodySchema() (json.RawMessage, bool) {
	if o.RequestBody == nil {
		return nil, false
	}
	for _, mt := range []string{"application/json", "multipart/form-data"} {
		if c, ok := o.RequestBody.Content[mt]; ok && len(c.Schema) > 0 {
			return c.Schema, true
		}
	}
	return nil, false
}

func isMethod(m string) bool {
	switch m {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}
