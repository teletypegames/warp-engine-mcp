#!/bin/sh
# Installs warp-engine-mcp from the release page and, when WARP_ENGINE_URL is
# set and the claude command exists, registers it with Claude Code.
#
#   curl -fsSL https://git.teletypegames.org/engines/warp-engine-mcp/raw/branch/master/install.sh | WARP_ENGINE_URL=https://teletypegames.org sh
#
# WARP_ENGINE_URL    the WarpEngine host to register (none: install only)
# WARP_ENGINE_TOKEN  an application token to register with it
# VERSION            release tag, e.g. v0.1.0 (default: the latest)
# INSTALL_DIR        default ~/.local/bin
# MCP_NAME           default warp-engine
# MCP_SCOPE          user (default), project or local
set -eu

FORGE=https://git.teletypegames.org
REPO=engines/warp-engine-mcp
BIN=warp-engine-mcp
INSTALL_DIR=${INSTALL_DIR:-$HOME/.local/bin}
MCP_NAME=${MCP_NAME:-warp-engine}
MCP_SCOPE=${MCP_SCOPE:-user}
WARP_ENGINE_URL=${WARP_ENGINE_URL:-}
WARP_ENGINE_TOKEN=${WARP_ENGINE_TOKEN:-}

say() { printf '%s\n' "$*" >&2; }
die() { say "warp-engine-mcp install: $*"; exit 1; }

command -v curl >/dev/null 2>&1 || die "curl is needed"

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) die "unsupported system $(uname -s); on Windows use install.ps1" ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) die "unsupported CPU $(uname -m)" ;;
esac

VERSION=${VERSION:-}
if [ -z "$VERSION" ]; then
  VERSION=$(curl -fsSL "$FORGE/api/v1/repos/$REPO/releases/latest" |
    sed -n 's/.*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)
  [ -n "$VERSION" ] || die "no release found at $FORGE/$REPO/releases"
fi

asset="$BIN-$os-$arch"
base="$FORGE/$REPO/releases/download/$VERSION"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

say "Downloading $BIN $VERSION ($os/$arch)"
curl -fsSL -o "$tmp/$asset" "$base/$asset" || die "download failed: $base/$asset"
curl -fsSL -o "$tmp/SHA256SUMS" "$base/SHA256SUMS" || die "download failed: $base/SHA256SUMS"

want=$(awk -v f="$asset" '$2 == f || $2 == "*" f { print $1 }' "$tmp/SHA256SUMS")
[ -n "$want" ] || die "$asset is not in SHA256SUMS"
if command -v sha256sum >/dev/null 2>&1; then
  got=$(sha256sum "$tmp/$asset" | awk '{ print $1 }')
else
  got=$(shasum -a 256 "$tmp/$asset" | awk '{ print $1 }')
fi
[ "$want" = "$got" ] || die "checksum mismatch for $asset"

mkdir -p "$INSTALL_DIR"
chmod 755 "$tmp/$asset"
mv -f "$tmp/$asset" "$INSTALL_DIR/$BIN"
say "Installed $INSTALL_DIR/$BIN"

case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *) say "Note: $INSTALL_DIR is not on your PATH." ;;
esac

if [ -z "$WARP_ENGINE_URL" ]; then
  say ""
  say "Register it with your MCP client, e.g. Claude Code:"
  say "  claude mcp add $MCP_NAME --scope $MCP_SCOPE -e WARP_ENGINE_URL=https://teletypegames.org -- $INSTALL_DIR/$BIN"
  exit 0
fi

if ! command -v claude >/dev/null 2>&1; then
  say ""
  say "No claude command found. Add this to your MCP client's configuration:"
  say "  command: $INSTALL_DIR/$BIN"
  say "  env:     WARP_ENGINE_URL=$WARP_ENGINE_URL${WARP_ENGINE_TOKEN:+ WARP_ENGINE_TOKEN=…}"
  exit 0
fi

set -- -e "WARP_ENGINE_URL=$WARP_ENGINE_URL"
[ -z "$WARP_ENGINE_TOKEN" ] || set -- "$@" -e "WARP_ENGINE_TOKEN=$WARP_ENGINE_TOKEN"
claude mcp remove "$MCP_NAME" --scope "$MCP_SCOPE" >/dev/null 2>&1 || true
claude mcp add "$MCP_NAME" --scope "$MCP_SCOPE" "$@" -- "$INSTALL_DIR/$BIN" >/dev/null ||
  die "claude mcp add failed"
say "Registered with Claude Code as '$MCP_NAME' ($MCP_SCOPE scope) for $WARP_ENGINE_URL"
"$INSTALL_DIR/$BIN" -list >/dev/null 2>&1 ||
  say "Warning: $BIN -list could not reach $WARP_ENGINE_URL; run it to see why."
