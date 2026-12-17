// Command warp-engine-mcp is an MCP server for a WarpEngine server. It runs
// on the machine of the MCP client (Claude Code, Claude Desktop, VS Code, any
// client that starts servers over stdio) and talks to one WarpEngine over
// HTTPS: its public catalog (WECP, the WarpEngine Catalog Protocol) and, with
// an admin token, its Admin API.
//
// # Install
//
// One line on macOS and Linux puts the binary in ~/.local/bin and, when the
// claude command is there and WARP_ENGINE_URL is set, registers it with
// Claude Code:
//
//	curl -fsSL https://git.teletypegames.org/engines/warp-engine-mcp/raw/branch/master/install.sh | WARP_ENGINE_URL=https://teletypegames.org sh
//
// On Windows, in PowerShell:
//
//	$env:WARP_ENGINE_URL="https://teletypegames.org"; irm https://git.teletypegames.org/engines/warp-engine-mcp/raw/branch/master/install.ps1 | iex
//
// The installers take these variables:
//
//   - WARP_ENGINE_URL: the server to register; without it nothing is registered.
//   - WARP_ENGINE_TOKEN: an application token to register with it.
//   - VERSION: a release tag such as v1.0.0; the latest release by default.
//   - INSTALL_DIR: where the binary goes; ~/.local/bin (Windows:
//     %LOCALAPPDATA%\Programs\warp-engine-mcp) by default.
//   - MCP_NAME: the server name in Claude Code; warp-engine by default.
//   - MCP_SCOPE: the Claude Code scope, user (default), project or local.
//
// The binaries are on the release page of the repository, built for Linux,
// macOS and Windows on amd64 and arm64, with a SHA256SUMS file the
// installers check. With Go at hand, the same program installs with (its
// ttg-go modules come from the forge, not the public Go proxy):
//
//	GOPRIVATE=git.teletypegames.org go install git.teletypegames.org/engines/warp-engine-mcp@latest
//
// # Run
//
// The client starts the program and speaks MCP on its stdin and stdout; the
// program logs to stderr. It is configured by environment variables, or the
// flags of the same meaning:
//
//	WARP_ENGINE_URL           -url           the WarpEngine host, e.g. https://teletypegames.org (required)
//	WARP_ENGINE_TOKEN         -token         an application token (optional)
//	WARP_ENGINE_READ_ONLY     -read-only     offer only the Admin API's reads
//	WARP_ENGINE_NO_ADMIN      -no-admin      leave the Admin API out
//	WARP_ENGINE_ALLOW_TOKENS  -allow-tokens  offer the application token operations too
//	                          -list          print the tools, then exit
//	                          -v             log the startup
//	                          -version       print the version, then exit
//
// Registered by hand in Claude Code:
//
//	claude mcp add warp-engine --scope user \
//	  -e WARP_ENGINE_URL=https://teletypegames.org \
//	  -e WARP_ENGINE_TOKEN=YOUR_TOKEN \
//	  -- ~/.local/bin/warp-engine-mcp
//
// In any client that reads an mcpServers JSON file (Claude Desktop,
// .mcp.json, Cursor):
//
//	{
//	  "mcpServers": {
//	    "warp-engine": {
//	      "command": "/home/me/.local/bin/warp-engine-mcp",
//	      "env": {
//	        "WARP_ENGINE_URL": "https://teletypegames.org",
//	        "WARP_ENGINE_TOKEN": "YOUR_TOKEN"
//	      }
//	    }
//	  }
//	}
//
// Check a setup without a client: warp-engine-mcp -list prints the tools
// the server would offer with this URL and token, and why the Admin API is
// left out if it is.
//
// # Tools
//
// The catalog tools need no token and are always there:
//
//	catalog_service       GET /api/service: engine and WECP version, page sizes, sign-in, Admin API address, public feeds
//	catalog_search        GET /api/software: one page of titles, filtered and sorted; a short summary or the full entries
//	catalog_software      one title's whole entry by name: releases, assets and their paths, links, access
//	catalog_facets        GET /api/software/facets: counts per status, platform, category and named tag
//	catalog_vocabulary    GET /api/software/vocabulary: the status and category keys and the named tags
//	catalog_highlighted   GET /api/software/highlighted: the featured title
//	catalog_platforms     GET /api/builds: platform labels and the asset kinds each expects
//	catalog_builds        GET /api/softwares/:name/builds: which asset kinds a title's releases miss
//	catalog_download      GET /api/download: save a release asset to a local file
//
// The catalog tools speak WECP api 6 to 11. An older engine's answers are read
// the same way: its asset kind cartridge is shown as package and a title's
// externalLinks as links.
//
// Named tags (WarpEngine 11.6, WECP api 11) are the engine's own labels with a
// fixed set of values each, such as origin (original, adaptation) or content
// (ai_generated, ai_assisted, handwritten); catalog_vocabulary lists them with
// their values, labels and badges. A title carries the tags it has as tags,
// tag → value, in the summary of catalog_search and in the full entries.
// catalog_search and catalog_facets filter on them with tags: an object tag →
// value, where a value is one value, a list or a comma-separated string, or a
// list of "tag:value". Values of one tag match any, several tags must all
// match, and none matches a title without a value for that tag:
//
//	{"tags": {"origin": ["original", "adaptation"], "content": "none"}}
//	{"tags": ["origin:adaptation", "content:ai_assisted"]}
//
// An engine before 11.6 ignores the filter and has no tags. The Admin API
// tools set them with software_update's tags (null removes one) and filter
// software_list with tag (origin:adaptation,content:none), as the engine's
// OpenAPI document describes.
//
// Status and category are named tags too from WarpEngine 12 (WECP api 12), and
// which titles go where is a rule over the tags per audience: public (the
// public feeds) and clients (what a store lists by default). catalog_search
// and catalog_facets take audience to see the catalog as that audience does,
// or a rule of their own with allow and deny, comma-separated "tag:value"
// entries that replace audience:
//
//	{"audience": "clients"}
//	{"allow": "category:game,category:tool", "deny": "status:demo"}
//
// catalog_vocabulary lists the audiences with their rules, and the
// storefronts a title's store links (kind store) point at. An engine before
// 12 ignores these filters.
//
// catalog_service lists the engine's public feeds, the ways its catalog
// leaves it (wecp, directory, assembly64, forks, activity_pub, a host's own
// types). Each has a key, a type, an audience, capabilities (a subset of
// static, dynamic, pushing and receiving), the version of its own contract
// and its platforms, plus its type's own fields. An engine on WECP api 8 or
// older gives no audience, capabilities or version: the tool shows empty
// capabilities and a null version for each of its feeds.
//
// The Admin API tools are not written into this program: at startup it reads
// the server's own OpenAPI document (the openapiUrl of /api/service) and
// makes one tool of each operation, named by its operationId, the same names
// the engine's built-in MCP endpoint uses: software_list, release_create,
// ci_repository_trigger, feed_check, download_summary and the rest (WarpEngine
// 6 and its Admin API v2; an older engine offers its own older names). A newer
// engine brings its new operations without a new release of this program.
//
// A tool's arguments are the operation's path parameters, query parameters
// and body fields in one object; the program puts each where it belongs. A
// body field given as null is sent as null, which clears it. The two upload
// operations (file_upload, software_image_upload) take a local file path in
// their file field and send the file as multipart form data; the engine's
// own MCP endpoint cannot offer these.
//
// The Admin API is left out, and the reason logged, when the server has it
// off, when there is no token, or when the token is refused. Otherwise
// admin_whoami tells the token's scopes and only the operations those scopes
// allow become tools: a token with admin:read alone gets the reads. With
// WARP_ENGINE_READ_ONLY the writes are left out whatever the token may do.
// The application token operations (scope admin:tokens) are left out unless
// WARP_ENGINE_ALLOW_TOKENS is set, as on the engine's own MCP endpoint: a
// token they create or rotate would land in the model's context, its
// transcript and its logs.
//
// # Tokens
//
// The token is a WarpEngine application token, made in the engine's admin
// (Application tokens) or with application_token_create. The catalog needs
// none; with one, a gated title tells whether its owner may download it. The
// Admin API needs a token holding an admin scope: admin:read for the reads,
// admin:write for changes, admin:tokens for the token operations.
//
// The token goes only to the configured host. The addresses /api/service
// hands out are moved onto that host, and a download that redirects to a
// storage host goes there without the Authorization header.
//
// # Packages
//
//   - [git.teletypegames.org/engines/warp-engine-mcp/engine]: the HTTP client of one WarpEngine server.
//   - [git.teletypegames.org/engines/warp-engine-mcp/catalog]: the WECP tools.
//   - [git.teletypegames.org/engines/warp-engine-mcp/admin]: the Admin API tools, made from its OpenAPI document.
//   - [git.teletypegames.org/engines/warp-engine-mcp/mcptool]: the tool type and the helpers they share.
//   - [git.teletypegames.org/engines/warp-engine-mcp/server]: puts the tools of one server into an MCP server.
package main
