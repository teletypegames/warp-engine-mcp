package catalog

import (
	"git.teletypegames.org/libs/ttg-go/wecp"

	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"git.teletypegames.org/engines/warp-engine-mcp/engine"
	"git.teletypegames.org/engines/warp-engine-mcp/mcptool"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// DefaultPerPage is how many titles [Tools]' catalog_search lists when the
// call does not say.
const DefaultPerPage = 20

// Prefix starts the name of every tool of this package.
const Prefix = "catalog_"

type obj = mcptool.Object

var filterProps = obj{
	"status":   mcptool.String("Comma-separated status keys (see catalog_vocabulary)"),
	"platform": mcptool.String("One platform slug: c64, tic80, godot, … (see catalog_platforms)"),
	"category": mcptool.String("One category key (see catalog_vocabulary)"),
	"q":        mcptool.String("Text matched against the title and the name"),
	"owner_id": mcptool.Integer("Only this publisher's titles", 1),
	"channel":  mcptool.Enum("beta: a newer beta may be the latest release", "beta"),
	"audience": mcptool.Enum("Only the titles this audience's rule lets through (WECP api 12; the rules are in catalog_vocabulary's audiences)", "public", "clients"),
	"allow":    mcptool.String("A rule of its own instead of audience (WECP api 12): comma-separated \"tag:value\" entries, e.g. category:game,category:tool. Entries of one tag are alternatives, several tags must all match; none as the value: no value of the tag"),
	"deny":     mcptool.String("Comma-separated \"tag:value\" entries that keep a title out, e.g. status:demo; with allow it makes the rule, and replaces audience"),
	"tags": obj{
		"description": "Named tags (WarpEngine 11.6, keys and values in catalog_vocabulary's tags): an object tag → value, " +
			"a list of values or a comma-separated string ({\"origin\": [\"original\", \"adaptation\"], \"content\": \"none\"}), " +
			"or a list of \"tag:value\" ([\"origin:adaptation\", \"content:none\"]). Values of one tag match any, several tags must all match; none: no value for that tag.",
		"anyOf": []any{
			obj{"type": "object", "additionalProperties": obj{"anyOf": []any{
				obj{"type": "string"}, obj{"type": "array", "items": obj{"type": "string"}},
			}}},
			obj{"type": "array", "items": obj{"type": "string"}},
			obj{"type": "string"},
		},
	},
}

var filterNames = []string{"status", "platform", "category", "q", "owner_id", "channel", "audience", "allow", "deny"}

// Tools returns the WECP tools for the server behind c. They need no token;
// with one, gated titles show whether its owner may download them.
func Tools(c *engine.Client) []mcptool.Tool {
	search := obj{
		"page":     mcptool.Integer("Page, from 1", 1),
		"per_page": mcptool.Integer(fmt.Sprintf("Titles a page (default %d; the server caps it)", DefaultPerPage), 1),
		"sort":     mcptool.Enum("Order", "title", "updated", "newest"),
		"detail":   mcptool.Enum("summary (default): one short line of fields a title; full: the whole WECP entry with every release and asset", "summary", "full"),
	}
	for k, v := range filterProps {
		search[k] = v
	}
	facets := obj{}
	for k, v := range filterProps {
		facets[k] = v
	}

	return []mcptool.Tool{
		{
			Def: &mcp.Tool{
				Name:  Prefix + "service",
				Title: "Server descriptor",
				Description: "GET /api/service: the engine version, the WECP api version, catalog page sizes, sign-in, where the Admin API is, " +
					"and the public feeds: each with its key, type, audience, capabilities (static, dynamic, pushing, receiving), " +
					"the version of its own contract and its platforms, plus its type's fields (a directory's urls, the forks feed's engineUrl, the activity_pub feed's instance …). " +
					"Below WECP api 9 capabilities is empty and version null.",
				InputSchema: mcptool.Schema(obj{}),
				Annotations: mcptool.Hints(true, false, true),
			},
			Handler: mcptool.Func(func(ctx context.Context, _ mcptool.Args) (*mcp.CallToolResult, error) {
				res, err := c.Do(ctx, engine.Request{URL: "/api/service"})
				if err != nil {
					return nil, err
				}
				return mcptool.RawJSON(wecp.NormalizeService(wecp.Normalize(res.Body, 0))), nil
			}),
		},
		{
			Def: &mcp.Tool{
				Name:  Prefix + "search",
				Title: "Search the catalog",
				Description: "GET /api/software: one page of the catalog, filtered and sorted. " +
					"The answer carries page, total, totalPages and nextPage; follow nextPage for more.",
				InputSchema: mcptool.Schema(search),
				Annotations: mcptool.Hints(true, false, true),
			},
			Handler: mcptool.Func(func(ctx context.Context, a mcptool.Args) (*mcp.CallToolResult, error) {
				return searchTool(ctx, c, a)
			}),
		},
		{
			Def: &mcp.Tool{
				Name:        Prefix + "software",
				Title:       "One title",
				Description: "The whole WECP entry of one title by its name (the key, not the title): the software, every release with its assets and paths, downloads and access.",
				InputSchema: mcptool.Schema(obj{
					"name":    mcptool.String("The software's name, e.g. blessingofra"),
					"channel": filterProps["channel"],
				}, "name"),
				Annotations: mcptool.Hints(true, false, true),
			},
			Handler: mcptool.Func(func(ctx context.Context, a mcptool.Args) (*mcp.CallToolResult, error) {
				return softwareTool(ctx, c, a)
			}),
		},
		{
			Def: &mcp.Tool{
				Name:  Prefix + "facets",
				Title: "Catalog counts",
				Description: "GET /api/software/facets: how many titles each status, platform, category and named tag value has under the given filters " +
					"(tags: tag → value → count, the titles without a value under the empty key).",
				InputSchema: mcptool.Schema(facets),
				Annotations: mcptool.Hints(true, false, true),
			},
			Handler: mcptool.Func(func(ctx context.Context, a mcptool.Args) (*mcp.CallToolResult, error) {
				q, err := filters(a)
				if err != nil {
					return nil, err
				}
				return get(ctx, c, "/api/software/facets", q)
			}),
		},
		{
			Def: &mcp.Tool{
				Name:  Prefix + "vocabulary",
				Title: "Statuses, categories and tags",
				Description: "GET /api/software/vocabulary: the status and category keys the catalog uses, with labels, order and counts, " +
					"and the named tags (tags: key, label, description and values with key, label, badgeLabel, abbr, badge and count; WarpEngine 11.6).",
				InputSchema: mcptool.Schema(obj{}),
				Annotations: mcptool.Hints(true, false, true),
			},
			Handler: mcptool.Func(func(ctx context.Context, _ mcptool.Args) (*mcp.CallToolResult, error) {
				return get(ctx, c, "/api/software/vocabulary", nil)
			}),
		},
		{
			Def: &mcp.Tool{
				Name:        Prefix + "highlighted",
				Title:       "Highlighted title",
				Description: "GET /api/software/highlighted: the title the server features, or null.",
				InputSchema: mcptool.Schema(obj{}),
				Annotations: mcptool.Hints(true, false, true),
			},
			Handler: mcptool.Func(func(ctx context.Context, _ mcptool.Args) (*mcp.CallToolResult, error) {
				return get(ctx, c, "/api/software/highlighted", nil)
			}),
		},
		{
			Def: &mcp.Tool{
				Name:        Prefix + "platforms",
				Title:       "Platforms and asset kinds",
				Description: "GET /api/builds: every platform slug with its label and the asset kinds a release on it carries.",
				InputSchema: mcptool.Schema(obj{}),
				Annotations: mcptool.Hints(true, false, true),
			},
			Handler: mcptool.Func(func(ctx context.Context, _ mcptool.Args) (*mcp.CallToolResult, error) {
				return get(ctx, c, "/api/builds", nil)
			}),
		},
		{
			Def: &mcp.Tool{
				Name:        Prefix + "builds",
				Title:       "Asset coverage of a title",
				Description: "GET /api/softwares/:name/builds: per release, which expected asset kinds are there and which are missing.",
				InputSchema: mcptool.Schema(obj{"name": mcptool.String("The software's name")}, "name"),
				Annotations: mcptool.Hints(true, false, true),
			},
			Handler: mcptool.Func(func(ctx context.Context, a mcptool.Args) (*mcp.CallToolResult, error) {
				name, err := a.String("name")
				if err != nil || name == "" {
					return nil, fmt.Errorf("name is required")
				}
				return get(ctx, c, "/api/softwares/"+url.PathEscape(name)+"/builds", nil)
			}),
		},
		{
			Def: &mcp.Tool{
				Name:  Prefix + "download",
				Title: "Download a file",
				Description: "GET /api/download?path=: saves a release asset to a local file and counts a download. " +
					"Take path from an asset of catalog_software. Gated titles need a token whose owner is entitled.",
				InputSchema: mcptool.Schema(obj{
					"path":      mcptool.String("The asset's path, e.g. /file/blessingofra/1.0.0/blessingofra.prg"),
					"dest":      mcptool.String("Local file, or directory to keep the server's file name in; ~/ is the home directory"),
					"overwrite": mcptool.Boolean("Replace an existing file"),
				}, "path", "dest"),
				Annotations: mcptool.Hints(false, false, true),
			},
			Handler: mcptool.Func(func(ctx context.Context, a mcptool.Args) (*mcp.CallToolResult, error) {
				return downloadTool(ctx, c, a)
			}),
		},
	}
}

func get(ctx context.Context, c *engine.Client, path string, q url.Values) (*mcp.CallToolResult, error) {
	res, err := c.Do(ctx, engine.Request{URL: path, Query: q})
	if err != nil {
		return nil, err
	}
	return mcptool.RawJSON(wecp.Normalize(res.Body, 0)), nil
}

func filters(a mcptool.Args) (url.Values, error) {
	q := url.Values{}
	for _, name := range filterNames {
		if !a.Has(name) {
			continue
		}
		v, err := a.String(name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if v != "" {
			q.Set(name, v)
		}
	}
	if a.Has("tags") {
		tags, err := TagQuery(a["tags"])
		if err != nil {
			return nil, err
		}
		for key, values := range tags {
			q[key] = values
		}
	}
	return q, nil
}

// TagQuery turns the tags argument of catalog_search and catalog_facets into
// the WECP tag filter: one tag[KEY]=v1,v2 parameter per tag. raw is an
// object tag → value, where a value is a string (comma-separated values
// allowed) or a list of strings, or a list of "tag:value" strings (also as
// one comma-separated string, origin:adaptation,content:none). An empty
// value means none (no value for that tag). It fails on any other shape, a
// list item without a colon or an empty tag key.
func TagQuery(raw json.RawMessage) (url.Values, error) {
	values := map[string][]string{}
	add := func(key, value string) error {
		key = strings.TrimSpace(key)
		if key == "" {
			return fmt.Errorf("tags: a tag key is empty")
		}
		for _, v := range strings.Split(value, ",") {
			v = strings.TrimSpace(v)
			if v == "" {
				v = "none"
			}
			values[key] = append(values[key], v)
		}
		return nil
	}
	var byKey map[string]json.RawMessage
	var pairs []string
	var text string
	if json.Unmarshal(raw, &text) == nil {
		raw, _ = json.Marshal(strings.Split(text, ","))
	}
	switch {
	case json.Unmarshal(raw, &byKey) == nil:
		for key, item := range byKey {
			var list []string
			if json.Unmarshal(item, &list) == nil {
				if len(list) == 0 {
					list = []string{""}
				}
				for _, v := range list {
					if err := add(key, v); err != nil {
						return nil, err
					}
				}
				continue
			}
			v, err := mcptool.Scalar(item)
			if err != nil {
				return nil, fmt.Errorf("tags.%s: want a value or a list of values", key)
			}
			if err := add(key, v); err != nil {
				return nil, err
			}
		}
	case json.Unmarshal(raw, &pairs) == nil:
		for _, pair := range pairs {
			key, v, ok := strings.Cut(pair, ":")
			if !ok {
				return nil, fmt.Errorf("tags: want \"tag:value\", not %q", pair)
			}
			if err := add(key, v); err != nil {
				return nil, err
			}
		}
	default:
		return nil, fmt.Errorf("tags: want an object tag → value or a list of \"tag:value\"")
	}
	q := url.Values{}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		q.Set("tag["+key+"]", strings.Join(values[key], ","))
	}
	return q, nil
}

func searchTool(ctx context.Context, c *engine.Client, a mcptool.Args) (*mcp.CallToolResult, error) {
	q, err := filters(a)
	if err != nil {
		return nil, err
	}
	page, err := a.Int("page", 1)
	if err != nil {
		return nil, err
	}
	perPage, err := a.Int("per_page", DefaultPerPage)
	if err != nil {
		return nil, err
	}
	q.Set("page", strconv.Itoa(max(page, 1)))
	q.Set("per_page", strconv.Itoa(max(perPage, 1)))
	if s, _ := a.String("sort"); s != "" {
		q.Set("sort", s)
	}
	detail, _ := a.String("detail")

	res, err := c.Do(ctx, engine.Request{URL: "/api/software", Query: q})
	if err != nil {
		return nil, err
	}
	body := wecp.Normalize(res.Body, 0)
	if detail == "full" {
		return mcptool.RawJSON(body), nil
	}
	var cat wecp.Catalog
	if err := json.Unmarshal(body, &cat); err != nil {
		return nil, fmt.Errorf("/api/software: %w", err)
	}
	return mcptool.JSON(Summarize(cat)), nil
}

func softwareTool(ctx context.Context, c *engine.Client, a mcptool.Args) (*mcp.CallToolResult, error) {
	name, err := a.String("name")
	if err != nil || name == "" {
		return nil, fmt.Errorf("name is required")
	}
	channel, _ := a.String("channel")
	entry, err := Find(ctx, c, name, channel)
	if err != nil {
		return nil, err
	}
	return mcptool.RawJSON(entry), nil
}

func downloadTool(ctx context.Context, c *engine.Client, a mcptool.Args) (*mcp.CallToolResult, error) {
	p, err := a.String("path")
	if err != nil || p == "" {
		return nil, fmt.Errorf("path is required")
	}
	dest, err := a.String("dest")
	if err != nil || dest == "" {
		return nil, fmt.Errorf("dest is required")
	}
	overwrite, err := a.Bool("overwrite")
	if err != nil {
		return nil, err
	}
	ref := "/api/download?" + url.Values{"path": {p}}.Encode()
	d, err := c.Download(ctx, ref, dest, overwrite)
	if err != nil {
		return nil, err
	}
	return mcptool.JSON(d), nil
}
