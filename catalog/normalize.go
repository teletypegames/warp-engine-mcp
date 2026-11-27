package catalog

import "encoding/json"

// API is the WECP version this program reads natively; an answer of an older
// engine is brought to it by [Normalize].
const API = 6

// KindPackage is the asset kind of a game's own file (a .prg, .tic, .love …)
// from WECP api 6 on.
const KindPackage = "package"

// KindCartridge is what engines before WECP api 6 called [KindPackage].
const KindCartridge = "cartridge"

// kindKeys are the WECP keys whose values are asset kinds: a kind, a list of
// kinds, or an object keyed by kind.
var kindKeys = map[string]bool{
	"kind": true, "kinds": true, "allKinds": true, "disabledKinds": true, "latestKinds": true,
	"expected": true, "required": true, "optional": true, "actual": true, "missing": true,
}

// Normalize brings a WECP answer of an engine before api 6 to the api 6
// shape: the asset kind [KindCartridge] becomes [KindPackage] wherever a kind
// stands, and a software's externalLinks becomes links (when it has no links
// already). api is the envelope version the answer came with; 0 reads it from
// the answer's own top-level "api" number, and an answer without one is
// treated as old, which is harmless: an api 6 engine has neither spelling. An
// answer of api 6 or later, or one that is not JSON, comes back unchanged.
func Normalize(body []byte, api int) []byte {
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return body
	}
	if api <= 0 {
		if top, ok := v.(map[string]any); ok {
			if n, ok := top["api"].(float64); ok {
				api = int(n)
			}
		}
	}
	if api >= API {
		return body
	}
	if !normalize(v) {
		return body
	}
	out, err := json.Marshal(v)
	if err != nil {
		return body
	}
	return out
}

// normalize rewrites v in place and reports whether it changed anything.
func normalize(v any) bool {
	changed := false
	switch t := v.(type) {
	case map[string]any:
		if links, ok := t["externalLinks"]; ok {
			if _, has := t["links"]; !has {
				t["links"] = links
			}
			delete(t, "externalLinks")
			changed = true
		}
		for key, value := range t {
			if kindKeys[key] {
				if renamed, ok := renameKinds(value); ok {
					t[key] = renamed
					changed = true
					continue
				}
			}
			changed = normalize(value) || changed
		}
	case []any:
		for _, item := range t {
			changed = normalize(item) || changed
		}
	}
	return changed
}

// renameKinds turns [KindCartridge] into [KindPackage] in a kind, a list of
// kinds or the keys of an object keyed by kind; ok is false when nothing was
// renamed (the caller then walks the value as usual).
func renameKinds(v any) (any, bool) {
	switch t := v.(type) {
	case string:
		if t == KindCartridge {
			return KindPackage, true
		}
	case []any:
		ok := false
		for i, item := range t {
			if item == KindCartridge {
				t[i] = KindPackage
				ok = true
			}
		}
		return t, ok
	case map[string]any:
		if value, has := t[KindCartridge]; has {
			if _, taken := t[KindPackage]; !taken {
				t[KindPackage] = value
			}
			delete(t, KindCartridge)
			return t, true
		}
	}
	return v, false
}
