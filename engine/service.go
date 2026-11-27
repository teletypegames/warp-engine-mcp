package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Service is the descriptor of GET /api/service: what the server is and
// what it offers. Only the fields this program uses are typed; Raw keeps the
// whole answer.
type Service struct {
	// Engine is "warp_engine".
	Engine string `json:"engine"`
	// Version is the engine version, "5.5.3".
	Version string `json:"version"`
	// API holds the WECP shape version and the catalog page sizes.
	API struct {
		Version int `json:"version"`
		Catalog struct {
			PageSize    int `json:"pageSize"`
			MaxPageSize int `json:"maxPageSize"`
		} `json:"catalog"`
	} `json:"api"`
	// Admin points at the Admin API, or is nil while the host has it off.
	Admin *Admin `json:"admin"`
	// Raw is the descriptor exactly as the server sent it.
	Raw json.RawMessage `json:"-"`
}

// Admin is the "admin" block of [Service]: where the Admin API lives.
type Admin struct {
	// Version is the Admin API version (2 from WarpEngine 6.0).
	Version int `json:"version"`
	// URL is the base address of the Admin API.
	URL string `json:"url"`
	// OpenAPIURL is the address of its OpenAPI 3.1 document.
	OpenAPIURL string `json:"openapiUrl"`
	// MCPURL is the engine's own MCP endpoint, or "" while that is off.
	MCPURL string `json:"mcpUrl"`
}

// Service fetches and decodes GET /api/service. A server older than
// WarpEngine 0.5 answers 404 here.
func (c *Client) Service(ctx context.Context) (*Service, error) {
	res, err := c.Do(ctx, Request{URL: "/api/service"})
	if err != nil {
		return nil, err
	}
	var s Service
	if err := json.Unmarshal(res.Body, &s); err != nil {
		return nil, fmt.Errorf("/api/service: not JSON: %w", err)
	}
	if s.Engine != "" && s.Engine != "warp_engine" {
		return nil, fmt.Errorf("/api/service: engine %q is not warp_engine", s.Engine)
	}
	s.Raw = res.Body
	return &s, nil
}

// Download is a file saved by [Client.Download].
type Download struct {
	// Path is where the file was written.
	Path string `json:"path"`
	// Bytes is its size.
	Bytes int64 `json:"bytes"`
	// ContentType is the Content-Type the server sent.
	ContentType string `json:"contentType,omitempty"`
}

// Download fetches the server path ref (an asset path such as
// "/file/game/1.0.0/game.prg", or "/api/download?path=…") and writes it to
// dest. When dest is an existing directory, or ends in a slash, the file
// keeps its own name inside it. An existing file is overwritten only when
// overwrite is set. The request has no time limit besides ctx.
func (c *Client) Download(ctx context.Context, ref, dest string, overwrite bool) (*Download, error) {
	if strings.TrimSpace(dest) == "" {
		return nil, errors.New("dest is empty")
	}
	dl := *c.http()
	dl.Timeout = 0
	cc := *c
	cc.HTTP = &dl
	res, err := cc.Open(ctx, Request{URL: ref})
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(res.Body, maxErrorBody))
		return nil, &HTTPError{Method: http.MethodGet, URL: res.Request.URL.String(), Status: res.StatusCode, Body: body}
	}

	target, err := downloadTarget(dest, fileName(res))
	if err != nil {
		return nil, err
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if !overwrite {
		flags |= os.O_EXCL
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(target, flags, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("%s exists; pass overwrite to replace it", target)
		}
		return nil, err
	}
	n, err := io.Copy(f, res.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(target)
		return nil, fmt.Errorf("writing %s: %w", target, err)
	}
	return &Download{Path: target, Bytes: n, ContentType: res.Header.Get("Content-Type")}, nil
}

func downloadTarget(dest, name string) (string, error) {
	if strings.HasPrefix(dest, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dest = filepath.Join(home, dest[2:])
	}
	if strings.HasSuffix(dest, "/") || strings.HasSuffix(dest, string(filepath.Separator)) {
		return filepath.Abs(filepath.Join(dest, name))
	}
	if st, err := os.Stat(dest); err == nil && st.IsDir() {
		return filepath.Abs(filepath.Join(dest, name))
	}
	return filepath.Abs(dest)
}

func fileName(res *http.Response) string {
	if _, params, err := mime.ParseMediaType(res.Header.Get("Content-Disposition")); err == nil {
		if n := filepath.Base(params["filename"]); n != "." && n != "/" && n != "" {
			return n
		}
	}
	p := res.Request.URL.Path
	if q := res.Request.URL.Query().Get("path"); q != "" {
		p = q
	}
	if u, err := url.PathUnescape(path.Base(p)); err == nil && u != "" && u != "/" && u != "." {
		return filepath.Base(u)
	}
	return "download"
}
