package catalog

import (
	"encoding/json"
	"testing"
)

func TestNormalizeOldAnswer(t *testing.T) {
	old := `{"api":5,"softwares":[{"software":{"name":"x","disabledKinds":["cartridge"],
	 "externalLinks":[{"label":"Store","url":"https://s"}]},
	 "releases":[{"assets":[{"kind":"cartridge","path":"/file/x/1/x.prg"},{"kind":"html","path":"/file/x/1/h"}]}]}]}`
	var got struct {
		Softwares []struct {
			Software struct {
				DisabledKinds []string          `json:"disabledKinds"`
				Links         []json.RawMessage `json:"links"`
				ExternalLinks []json.RawMessage `json:"externalLinks"`
			} `json:"software"`
			Releases []Release `json:"releases"`
		} `json:"softwares"`
	}
	if err := json.Unmarshal(Normalize([]byte(old), 0), &got); err != nil {
		t.Fatal(err)
	}
	e := got.Softwares[0]
	if e.Releases[0].Assets[0].Kind != KindPackage || e.Releases[0].Assets[1].Kind != "html" {
		t.Errorf("kinds = %+v", e.Releases[0].Assets)
	}
	if e.Software.DisabledKinds[0] != KindPackage {
		t.Errorf("disabledKinds = %v", e.Software.DisabledKinds)
	}
	if len(e.Software.Links) != 1 || e.Software.ExternalLinks != nil {
		t.Errorf("links = %d, externalLinks = %d", len(e.Software.Links), len(e.Software.ExternalLinks))
	}
	if e.Releases[0].Assets[0].Path != "/file/x/1/x.prg" {
		t.Errorf("a path changed: %q", e.Releases[0].Assets[0].Path)
	}
}

func TestNormalizeBuildsAndFacets(t *testing.T) {
	builds := `{"platforms":{"c64":{"kinds":["cartridge","docs"],"required":["cartridge"]}},"allKinds":["cartridge"],
	 "kindCounts":{"cartridge":2}}`
	out := string(Normalize([]byte(builds), 0))
	want := `{"allKinds":["package"],"kindCounts":{"cartridge":2},"platforms":{"c64":{"kinds":["package","docs"],"required":["package"]}}}`
	if out != want {
		t.Errorf("got %s\nwant %s", out, want)
	}
	facets := `{"kinds":{"cartridge":3,"html":1}}`
	if out := string(Normalize([]byte(facets), 0)); out != `{"kinds":{"html":1,"package":3}}` {
		t.Errorf("facets: %s", out)
	}
}

func TestNormalizeLeavesApi6Alone(t *testing.T) {
	body := []byte(`{"api":6,"softwares":[{"software":{"externalLinks":[]},"releases":[{"assets":[{"kind":"cartridge"}]}]}]}`)
	if out := Normalize(body, 0); string(out) != string(body) {
		t.Errorf("api 6 answer changed: %s", out)
	}
	if out := Normalize([]byte(`{"kind":"cartridge"}`), 6); string(out) != `{"kind":"cartridge"}` {
		t.Errorf("explicit api 6 changed it: %s", out)
	}
	if out := Normalize([]byte(`not json`), 0); string(out) != "not json" {
		t.Errorf("non-JSON changed: %s", out)
	}
}
