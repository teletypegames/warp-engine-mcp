# CLAUDE.md

warp-engine-mcp: an MCP server (stdio) for one WarpEngine server, module
`git.teletypegames.org/engines/warp-engine-mcp`. The WECP catalog tools are
written by hand (`catalog/`); the Admin API tools are made at startup from the
server's OpenAPI document (`admin/`), so a new engine operation needs no change
here. The documentation lives in the source: the package comments are the
manual (the `main` package's `doc.go` is the user guide) and the doc comments
the reference. Every release tag publishes it to
https://wiki.teletypegames.org/godoc/warp-engine-mcp/latest/ ; `README.md` only
holds the one-line installers and a link there.

## Layout

- `main.go`: flags and environment, then `server.New` and stdio.
- `server/`: builds the `mcp.Server` from the descriptor, catalog first, admin
  when the token can use it.
- `engine/`: the HTTP client; the token only ever goes to the configured host
  (`Client.Rebase`).
- `catalog/`: the WECP tools, `catalog_*`; the WECP types, the reading of older
  engines (`Normalize`) and the service descriptor come from the ttg-go module
  `git.teletypegames.org/libs/ttg-go/wecp` (a change there is a new `wecp/vX.Y.Z`
  tag, then `go get` here; `GOPRIVATE=git.teletypegames.org`).
- `admin/`: OpenAPI → tools, scope filter, argument split (path, query, body,
  multipart from local files).
- `mcptool/`: the shared tool type, schema builders and results.
- `install.sh`, `install.ps1`: download the release binary, check
  `SHA256SUMS`, register with Claude Code. No prompts: they run piped.

## Documenting code: write for Go doc

CI fails on any exported identifier without a doc comment (`revive` with
`revive.toml`). Every exported type, function, method, constant and variable
gets a doc comment starting with its name; every package a package comment in
its `doc.go`. Say what the thing does, takes, returns and fails with, not its
history: the why of a change goes in the commit. Go doc syntax, not Markdown:
`[Name]` links, `# Heading` only in package comments, `-` lists, code indented.
When a tool, flag, environment variable or installer variable changes, update
the user guide in `doc.go` too.

Check before committing:

    gofmt -l . && go vet ./... && go test ./...
    revive -config revive.toml -set_exit_status ./...     # must print nothing
    doc2go -out /tmp/wem-doc -home git.teletypegames.org/engines/warp-engine-mcp ./...

`admin/testdata/openapi.json` is an Admin API v2 document (WarpEngine 11.6, with the software's named tags). The
tests do not depend on its operation names beyond the stable ones (software_*,
file_*, application_token_*, admin_whoami) and take the Admin API path from
its `servers` URL, so refreshing it is one copy, then `go test ./...`:

    cp <openapi.json> admin/testdata/openapi.json && go test ./...
    curl -sf -H "Authorization: Bearer $TOKEN" <host>/api/admin/v2/openapi.json > admin/testdata/openapi.json

`TestTestdataIsAdminAPIv2` fails on a v1 document.

## Releases

A release is a `vX.Y.Z` tag on master. Its pipeline runs the checks, then
`release` builds six static binaries (linux, darwin, windows × amd64, arm64)
with `main.version` set to the tag, writes `SHA256SUMS` and uploads them as the
Gitea release the installers read, and `publish-godoc` uploads the doc2go HTML
as the generic package `engines/warp-engine-mcp-godoc/<version>`, which the
wiki-fetcher unpacks under `/godoc/`.
