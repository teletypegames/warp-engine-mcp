package catalog

import (
	"context"
	"encoding/json"
	"fmt"

	"git.teletypegames.org/engines/warp-engine-mcp/engine"
	"git.teletypegames.org/libs/ttg-go/wecp"
)

// Summary is the short form of a [wecp.Catalog] page that catalog_search returns.
type Summary struct {
	// Page, Total, TotalPages and NextPage are those of the page.
	Page       int  `json:"page"`
	Total      int  `json:"total"`
	TotalPages int  `json:"totalPages"`
	NextPage   *int `json:"nextPage"`
	// Softwares are the short entries.
	Softwares []SummaryEntry `json:"softwares"`
}

// SummaryEntry is one title of a [Summary].
type SummaryEntry struct {
	ID             int               `json:"id"`
	Name           string            `json:"name"`
	Title          string            `json:"title"`
	Author         string            `json:"author,omitempty"`
	Desc           string            `json:"desc,omitempty"`
	Platform       string            `json:"platform"`
	Status         string            `json:"status"`
	Category       *string           `json:"category"`
	Highlighted    bool              `json:"highlighted,omitempty"`
	Tags           map[string]string `json:"tags,omitempty"`
	LatestVersion  string            `json:"latestVersion,omitempty"`
	LatestKinds    []string          `json:"latestKinds,omitempty"`
	Releases       int               `json:"releases"`
	WebPlayable    bool              `json:"webPlayable"`
	TotalDownloads int               `json:"totalDownloads"`
}

// Summarize shortens the page: each title on one line of fields, with the
// latest version and the asset kinds it carries instead of every release.
func Summarize(c wecp.Catalog) Summary {
	s := Summary{Page: c.Page, Total: c.Total, TotalPages: c.TotalPages, NextPage: c.NextPage,
		Softwares: make([]SummaryEntry, 0, len(c.Softwares))}
	for _, e := range c.Softwares {
		se := SummaryEntry{
			ID: e.Software.ID, Name: e.Software.Name, Title: e.Software.Title, Author: e.Software.Author,
			Desc: e.Software.Desc, Platform: e.Software.Platform, Status: e.Software.Status,
			Category: e.Software.Category, Highlighted: e.Software.Highlighted, Tags: e.Software.Tags,
			Releases: len(e.Releases), WebPlayable: e.WebPlayableRelease != nil, TotalDownloads: e.TotalDownloads,
		}
		if r := e.LatestRelease; r != nil {
			se.LatestVersion = r.Version
			for _, a := range r.Assets {
				se.LatestKinds = append(se.LatestKinds, a.Kind)
			}
		}
		s.Softwares = append(s.Softwares, se)
	}
	return s
}

// Find returns the whole WECP entry of the title called name through c, as
// [wecp.Find] gives it (brought to WECP api 6); channel is "" or "beta".
func Find(ctx context.Context, c *engine.Client, name, channel string) (json.RawMessage, error) {
	entry, err := wecp.Find(ctx, c, name, channel)
	if err != nil {
		return nil, fmt.Errorf("%w; catalog_search with q finds it by title", err)
	}
	return entry, nil
}
