// Package server builds the MCP server of one WarpEngine server.
//
// [New] reads the engine's /api/service descriptor, adds the WECP tools of
// [git.teletypegames.org/engines/warp-engine-mcp/catalog], then the Admin API
// tools of [git.teletypegames.org/engines/warp-engine-mcp/admin] when the
// server has the Admin API and the token can use it, and gives the client
// instructions that say which is which. Run the result on any transport:
//
//	s, err := server.New(ctx, server.Config{URL: "https://teletypegames.org", Token: token, Version: "0.1.0"})
//	err = s.MCP.Run(ctx, &mcp.StdioTransport{})
//
// Only an unreachable engine, or a server that is not a WarpEngine, makes
// [New] fail. An Admin API that is off, missing a token or refusing it is
// logged to [Config.Logger] and left out, and the catalog still works.
package server
