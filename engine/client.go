package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultTimeout is how long one request may take when [Client.HTTP] is nil.
const DefaultTimeout = 60 * time.Second

// maxErrorBody is how much of a failed answer an [*HTTPError] keeps.
const maxErrorBody = 8 << 10

// Client talks to one WarpEngine server. The zero value is not usable: set
// BaseURL, or build one with [New].
type Client struct {
	// BaseURL is the address of the host application that mounts WarpEngine,
	// without a trailing slash: "https://teletypegames.org".
	BaseURL string
	// Token is the application token sent as "Authorization: Bearer", or ""
	// to call anonymously. WECP takes it everywhere and needs it nowhere; the
	// Admin API needs it everywhere.
	Token string
	// UserAgent is sent with every request when not empty.
	UserAgent string
	// HTTP is the client the requests go through; nil means a client with
	// [DefaultTimeout]. Go drops the Authorization header on a redirect to
	// another host, so a 302 to a storage URL does not leak the token.
	HTTP *http.Client
}

// New returns a [Client] for the server at baseURL, signed in with token
// ("" for none). It fails when baseURL is not an absolute http or https URL.
func New(baseURL, token, userAgent string) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return nil, fmt.Errorf("engine URL %q: %w", baseURL, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return nil, fmt.Errorf("engine URL %q: want http(s)://host", baseURL)
	}
	u.RawQuery, u.Fragment = "", ""
	return &Client{
		BaseURL:   strings.TrimRight(u.String(), "/"),
		Token:     strings.TrimSpace(token),
		UserAgent: userAgent,
	}, nil
}

// Request is one call to the server.
type Request struct {
	// Method is the HTTP method; "" means GET.
	Method string
	// URL is either absolute or a path under [Client.BaseURL] ("/api/service").
	URL string
	// Query is added to the URL's query string.
	Query url.Values
	// Body is sent as the request body when not nil.
	Body io.Reader
	// ContentType is the Content-Type of Body.
	ContentType string
}

// Response is a finished call: its status, headers and the whole body.
type Response struct {
	// Status is the HTTP status code.
	Status int
	// Header holds the response headers.
	Header http.Header
	// Body is the response body, read to the end.
	Body []byte
}

// HTTPError is the error of a call the server answered with a status of 400
// or more. Body is the start of the answer, usually WarpEngine's
// {"error": …, "details": …} JSON.
type HTTPError struct {
	// Method and URL say which call failed.
	Method, URL string
	// Status is the HTTP status code.
	Status int
	// Body is at most the first 8 KiB of the answer.
	Body []byte
}

// Error reports the call, the status and the answer.
func (e *HTTPError) Error() string {
	body := strings.TrimSpace(string(e.Body))
	if body == "" {
		return fmt.Sprintf("%s %s: %d %s", e.Method, e.URL, e.Status, http.StatusText(e.Status))
	}
	return fmt.Sprintf("%s %s: %d %s: %s", e.Method, e.URL, e.Status, http.StatusText(e.Status), body)
}

// StatusOf returns the status of an [*HTTPError] in err's chain, or 0.
func StatusOf(err error) int {
	var he *HTTPError
	if errors.As(err, &he) {
		return he.Status
	}
	return 0
}

// Resolve turns a path under [Client.BaseURL] or an absolute URL into an
// absolute URL, adding query to its query string.
func (c *Client) Resolve(ref string, query url.Values) (string, error) {
	base, err := url.Parse(c.BaseURL + "/")
	if err != nil {
		return "", err
	}
	r, err := url.Parse(ref)
	if err != nil {
		return "", fmt.Errorf("URL %q: %w", ref, err)
	}
	if !r.IsAbs() {
		r = base.ResolveReference(&url.URL{Path: strings.TrimLeft(r.Path, "/"), RawQuery: r.RawQuery})
	}
	if len(query) > 0 {
		q := r.Query()
		for k, vs := range query {
			for _, v := range vs {
				q.Add(k, v)
			}
		}
		r.RawQuery = q.Encode()
	}
	return r.String(), nil
}

// Rebase moves an absolute URL the server handed out onto the scheme and
// host of [Client.BaseURL], keeping its path and query. A server behind a
// proxy may name itself by an inner address; the token then only ever goes
// to the address the user configured. A relative ref comes back as is.
func (c *Client) Rebase(ref string) string {
	u, err := url.Parse(ref)
	if err != nil || !u.IsAbs() {
		return ref
	}
	b, err := url.Parse(c.BaseURL)
	if err != nil {
		return ref
	}
	u.Scheme, u.Host, u.User = b.Scheme, b.Host, nil
	return u.String()
}

// Open sends req and returns the live answer, whatever its status; the caller
// closes its body. It fails only when the request could not be made.
func (c *Client) Open(ctx context.Context, req Request) (*http.Response, error) {
	method := req.Method
	if method == "" {
		method = http.MethodGet
	}
	target, err := c.Resolve(req.URL, req.Query)
	if err != nil {
		return nil, err
	}
	hr, err := http.NewRequestWithContext(ctx, method, target, req.Body)
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Accept", "application/json")
	if req.ContentType != "" {
		hr.Header.Set("Content-Type", req.ContentType)
	}
	if c.UserAgent != "" {
		hr.Header.Set("User-Agent", c.UserAgent)
	}
	if c.Token != "" {
		hr.Header.Set("Authorization", "Bearer "+c.Token)
	}
	return c.http().Do(hr)
}

// Do sends req and reads the whole answer. A status of 400 or more comes
// back as an [*HTTPError] together with the [Response].
func (c *Client) Do(ctx context.Context, req Request) (*Response, error) {
	res, err := c.Open(ctx, req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("%s %s: reading the answer: %w", res.Request.Method, res.Request.URL, err)
	}
	out := &Response{Status: res.StatusCode, Header: res.Header, Body: body}
	if res.StatusCode >= 400 {
		if len(body) > maxErrorBody {
			body = body[:maxErrorBody]
		}
		return out, &HTTPError{Method: res.Request.Method, URL: res.Request.URL.String(), Status: res.StatusCode, Body: body}
	}
	return out, nil
}

// Fetch gets ref (see [Client.Resolve]) with query and returns the body; it
// makes [Client] a [wecp.Fetcher], so the WECP readers go through its token
// and host.
func (c *Client) Fetch(ctx context.Context, ref string, query url.Values) ([]byte, error) {
	res, err := c.Do(ctx, Request{URL: ref, Query: query})
	if err != nil {
		return nil, err
	}
	return res.Body, nil
}

// GetJSON fetches ref (see [Client.Resolve]) with query and decodes the JSON
// answer into out.
func (c *Client) GetJSON(ctx context.Context, ref string, query url.Values, out any) error {
	res, err := c.Do(ctx, Request{URL: ref, Query: query})
	if err != nil {
		return err
	}
	if err := json.Unmarshal(res.Body, out); err != nil {
		return fmt.Errorf("GET %s: not JSON: %w", ref, err)
	}
	return nil
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: DefaultTimeout}
}
