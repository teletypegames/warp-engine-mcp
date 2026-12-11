package catalog

import (
	"encoding/json"
	"testing"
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
