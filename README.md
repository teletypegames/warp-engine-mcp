# warp-engine-mcp

An MCP server for a [WarpEngine](https://wiki.teletypegames.org/engines/warp-engine)
server. It runs locally over stdio, so it works with Claude Code, Claude Desktop,
VS Code and any other MCP client, and it talks to one WarpEngine:

- **its catalog (WECP)**: search, titles, releases, platforms and downloads. No token needed.
  It reads WECP api 6 to 11 and older engines alike; `catalog_service` lists the
  engine's public feeds with their capabilities and contract versions, and
  `catalog_search` filters on the named tags (origin, content …) and shows them.
- **its Admin API**, given an admin token: one tool for each operation, built at
  startup from the server's own OpenAPI document. Only the operations the
  token's scopes allow are offered, and file uploads work from local paths.

## Install

macOS and Linux:

```sh
curl -fsSL https://git.teletypegames.org/engines/warp-engine-mcp/raw/branch/master/install.sh | WARP_ENGINE_URL=https://teletypegames.org sh
```

Windows (PowerShell):

```powershell
$env:WARP_ENGINE_URL="https://teletypegames.org"; irm https://git.teletypegames.org/engines/warp-engine-mcp/raw/branch/master/install.ps1 | iex
```

The installer downloads the latest release binary and checks it against
`SHA256SUMS`. If the `claude` command is present, it also registers the binary
with Claude Code as `warp-engine`. For the Admin API tools, also set
`WARP_ENGINE_TOKEN=…` (an application token with admin scopes). Without
`WARP_ENGINE_URL` the installer only installs the binary. With Go installed:
`GOPRIVATE=git.teletypegames.org go install git.teletypegames.org/engines/warp-engine-mcp@latest`.

**Documentation:** <https://wiki.teletypegames.org/godoc/warp-engine-mcp/latest/>
covers configuration, every tool, tokens and the packages. It is built from the
package comments on every release tag.

## License

MIT — see [`LICENSE.md`](LICENSE.md). Copyright © 2026 Teletype Games.
