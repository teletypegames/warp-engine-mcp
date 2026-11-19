package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"git.teletypegames.org/engines/warp-engine-mcp/server"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(server.Name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	urlFlag := fs.String("url", os.Getenv("WARP_ENGINE_URL"), "WarpEngine host address (env WARP_ENGINE_URL)")
	tokenFlag := fs.String("token", "", "application token (prefer env WARP_ENGINE_TOKEN)")
	readOnly := fs.Bool("read-only", envBool("WARP_ENGINE_READ_ONLY"), "offer only the Admin API's reads (env WARP_ENGINE_READ_ONLY)")
	noAdmin := fs.Bool("no-admin", envBool("WARP_ENGINE_NO_ADMIN"), "leave the Admin API out (env WARP_ENGINE_NO_ADMIN)")
	allowTokens := fs.Bool("allow-tokens", envBool("WARP_ENGINE_ALLOW_TOKENS"), "offer the application token operations too (env WARP_ENGINE_ALLOW_TOKENS)")
	list := fs.Bool("list", false, "print the tools this server would offer, then exit")
	showVersion := fs.Bool("version", false, "print the version, then exit")
	verbose := fs.Bool("v", false, "log the startup to stderr")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: %s [flags]\n\nAn MCP server on stdio for a WarpEngine server: its catalog (WECP) and its Admin API.\n\n", server.Name)
		fs.PrintDefaults()
	}
	if err := fs.Parse(argv); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, server.Name, version)
		return 0
	}
	token := *tokenFlag
	if token == "" {
		token = os.Getenv("WARP_ENGINE_TOKEN")
	}
	if strings.TrimSpace(*urlFlag) == "" {
		fmt.Fprintln(stderr, "warp-engine-mcp: set WARP_ENGINE_URL or -url to the WarpEngine host, e.g. https://teletypegames.org")
		return 2
	}

	level := slog.LevelWarn
	if *verbose || *list {
		level = slog.LevelInfo
	}
	logger := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: level}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	startCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	srv, err := server.New(startCtx, server.Config{
		URL: *urlFlag, Token: token, ReadOnly: *readOnly, NoAdmin: *noAdmin, AllowTokens: *allowTokens, Version: version, Logger: logger,
	})
	cancel()
	if err != nil {
		fmt.Fprintln(stderr, "warp-engine-mcp:", err)
		return 1
	}

	if *list {
		for _, t := range srv.Tools {
			fmt.Fprintf(stdout, "%-32s %s\n", t.Def.Name, t.Def.Title)
		}
		return 0
	}

	if err := srv.MCP.Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
		fmt.Fprintln(stderr, "warp-engine-mcp:", err)
		return 1
	}
	return 0
}

func envBool(name string) bool {
	b, _ := strconv.ParseBool(os.Getenv(name))
	return b
}
