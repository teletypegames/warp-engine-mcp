package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"

	"git.teletypegames.org/engines/warp-engine-mcp/engine"
)

// findPageSize is the page size [Find] asks for; the server caps it at its
// maxPageSize.
const findPageSize = 200

// Catalog is one page of GET /api/software (WECP api 6; an older engine's
// page is read through [Normalize]).
type Catalog struct {
	// API is the envelope version, 6 from WarpEngine 6.0 on.
	API int `json:"api"`
	// Page is this page, from 1.
	Page int `json:"page"`
	// PerPage is the page size the server used.
	PerPage int `json:"perPage"`
	// Total counts the matching titles on every page.
	Total int `json:"total"`
	// TotalPages is the number of pages.
	TotalPages int `json:"totalPages"`
	// NextPage is the next page, or nil on the last one.
	NextPage *int `json:"nextPage"`
	// Softwares are the entries of this page.
	Softwares []Entry `json:"softwares"`
}

// Entry is one title of the catalog with its releases.
type Entry struct {
	// Software is the title itself.
	Software Software `json:"software"`
	// Releases are its releases, newest first.
	Releases []Release `json:"releases"`
	// LatestRelease is the newest stable release (with channel=beta, the
	// newest of stable and beta), or nil.
	LatestRelease *Release `json:"latestRelease"`
	// WebPlayableRelease is LatestRelease when it has an "html" asset.
	WebPlayableRelease *Release `json:"webPlayableRelease"`
	// TotalDownloads counts every download of every release.
	TotalDownloads int `json:"totalDownloads"`
}

// Software is the "software" object of an [Entry]; only the fields a summary
// needs are typed.
type Software struct {
	// ID is the record id, the one the Admin API takes.
	ID int `json:"id"`
	// Name is the key of the title.
	Name string `json:"name"`
	// Title is its display name.
	Title string `json:"title"`
	// Author is who made it.
	Author string `json:"author"`
	// Desc is the short description.
	Desc string `json:"desc"`
	// Platform is the platform slug.
	Platform string `json:"platform"`
	// Status is a status key of the vocabulary.
	Status string `json:"status"`
	// Category is a category key of the vocabulary, or nil.
	Category *string `json:"category"`
	// Highlighted says whether the server features it.
	Highlighted bool `json:"highlighted"`
	// Tags are its named tags, tag key → value key, only the set ones
	// (WarpEngine 11.6; empty on an older engine).
	Tags map[string]string `json:"tags,omitempty"`
}

// Release is a release of an [Entry]; only the fields a summary needs are typed.
type Release struct {
	// ID is the record id.
	ID int `json:"id"`
	// Version is "1.0.0" or "1.1.0-beta.1".
	Version string `json:"version"`
	// Channel is "stable" or "beta".
	Channel string `json:"channel"`
	// Assets are the files of the release.
	Assets []Asset `json:"assets"`
}

// Asset is one file of a [Release].
type Asset struct {
	// Kind is the asset kind: html, package, win_x64, source, … ([KindPackage]
	// was cartridge before WECP api 6).
	Kind string `json:"kind"`
	// Path is the server path to hand to /api/download.
	Path string `json:"path"`
}

// Summary is the short form of a [Catalog] page that catalog_search returns.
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

// Summary shortens the page: each title on one line of fields, with the
// latest version and the asset kinds it carries instead of every release.
func (c Catalog) Summary() Summary {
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

// Find returns the whole WECP entry of the title called name, as the server
// sent it but brought to WECP api 6 by [Normalize]. It searches the catalog for name and follows the pages until the
// entry whose software.name is exactly name; channel is "" or "beta".
func Find(ctx context.Context, c *engine.Client, name, channel string) (json.RawMessage, error) {
	for page := 1; ; {
		q := url.Values{"q": {name}, "page": {strconv.Itoa(page)}, "per_page": {strconv.Itoa(findPageSize)}}
		if channel != "" {
			q.Set("channel", channel)
		}
		var raw struct {
			API       int               `json:"api"`
			NextPage  *int              `json:"nextPage"`
			Softwares []json.RawMessage `json:"softwares"`
		}
		if err := c.GetJSON(ctx, "/api/software", q, &raw); err != nil {
			return nil, err
		}
		for _, e := range raw.Softwares {
			var probe struct {
				Software struct {
					Name string `json:"name"`
				} `json:"software"`
			}
			if json.Unmarshal(e, &probe) == nil && probe.Software.Name == name {
				return Normalize(e, raw.API), nil
			}
		}
		if raw.NextPage == nil || *raw.NextPage <= page {
			return nil, fmt.Errorf("no title named %q in the catalog; catalog_search with q finds it by title", name)
		}
		page = *raw.NextPage
	}
}
