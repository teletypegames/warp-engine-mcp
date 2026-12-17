package catalog

import (
	"encoding/json"
	"testing"

	"git.teletypegames.org/engines/warp-engine-mcp/mcptool"
)

func TestTagQuery(t *testing.T) {
	cases := map[string]map[string]string{
		`{"origin":"original,adaptation","content":"none"}`: {"tag[origin]": "original,adaptation", "tag[content]": "none"},
		`{"origin":["original","adaptation"],"content":""}`: {"tag[origin]": "original,adaptation", "tag[content]": "none"},
		`{"origin":[]}`: {"tag[origin]": "none"},
		`["origin:original","origin:adaptation","content:"]`: {"tag[origin]": "original,adaptation", "tag[content]": "none"},
		`"origin:adaptation,content:none"`:                   {"tag[origin]": "adaptation", "tag[content]": "none"},
		`{}`:                                                 {},
	}
	for raw, want := range cases {
		q, err := TagQuery(json.RawMessage(raw))
		if err != nil {
			t.Errorf("%s: %v", raw, err)
			continue
		}
		if len(q) != len(want) {
			t.Errorf("%s: got %v", raw, q)
		}
		for key, value := range want {
			if q.Get(key) != value {
				t.Errorf("%s: %s = %q, want %q", raw, key, q.Get(key), value)
			}
		}
	}
}

func TestTagQueryRefusesOtherShapes(t *testing.T) {
	for _, raw := range []string{`["origin"]`, `[":x"]`, `42`, `{"origin":{"a":1}}`, `{"":"x"}`} {
		if q, err := TagQuery(json.RawMessage(raw)); err == nil {
			t.Errorf("%s was taken: %v", raw, q)
		}
	}
}

func TestFiltersPassTheAudienceRule(t *testing.T) {
	a := mcptool.Args{
		"audience": json.RawMessage(`"clients"`),
		"allow":    json.RawMessage(`"category:game,category:tool"`),
		"deny":     json.RawMessage(`"status:demo"`),
	}
	q, err := filters(a)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"audience": "clients", "allow": "category:game,category:tool", "deny": "status:demo"}
	for key, value := range want {
		if q.Get(key) != value {
			t.Errorf("%s = %q, want %q", key, q.Get(key), value)
		}
	}
}
