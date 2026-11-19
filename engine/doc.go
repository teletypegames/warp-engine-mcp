// Package engine is the HTTP client of one WarpEngine server.
//
// A [Client] holds the host address and an optional application token, and
// sends every request with "Accept: application/json", the token as a bearer
// and a User-Agent. [Client.Do] reads the whole answer and turns a status of
// 400 or more into an [*HTTPError] that keeps the server's error JSON.
//
//	c, err := engine.New("https://teletypegames.org", os.Getenv("WARP_ENGINE_TOKEN"), "my-tool/1.0")
//	svc, err := c.Service(ctx)           // GET /api/service
//	fmt.Println(svc.Version, svc.Admin != nil)
//
// # Addresses
//
// A request URL is a path under the host ("/api/software") or an absolute URL.
// The descriptor of /api/service names the Admin API by absolute URLs, which
// a server behind a proxy may spell with an inner host; [Client.Rebase] moves
// them onto the configured host so the token never leaves it.
//
// # Downloads
//
// [Client.Download] streams a file to disk without the client timeout. Go
// drops the Authorization header when a redirect leads to another host, so a
// 302 to a storage URL is followed without the token.
package engine
