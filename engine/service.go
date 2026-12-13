package engine

import (
	"git.teletypegames.org/libs/ttg-go/wecp"

	"context"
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

// Service fetches and decodes GET /api/service with [wecp.GetService]. A
// server older than WarpEngine 0.5 answers 404 here.
func (c *Client) Service(ctx context.Context) (*wecp.Service, error) {
	return wecp.GetService(ctx, c)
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
