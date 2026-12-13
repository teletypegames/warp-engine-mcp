package server

import (
	"git.teletypegames.org/libs/ttg-go/wecp"

	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"git.teletypegames.org/engines/warp-engine-mcp/admin"
	"git.teletypegames.org/engines/warp-engine-mcp/catalog"
	"git.teletypegames.org/engines/warp-engine-mcp/engine"
	"git.teletypegames.org/engines/warp-engine-mcp/mcptool"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Name is the MCP implementation name the server reports.
const Name = "warp-engine-mcp"

// Config is what [New] needs.
type Config struct {
	// URL is the address of the WarpEngine host: "https://teletypegames.org".
	URL string
	// Token is an application token, or "" for the catalog only.
	Token string
	// ReadOnly offers only the Admin API's GET operations.
	ReadOnly bool
	// NoAdmin leaves the Admin API out even when the token could use it.
	NoAdmin bool
	// AllowTokens offers the application token operations too (see
	// [admin.Options.AllowTokens]).
	AllowTokens bool
	// Version is this program's version, reported to the client.
	Version string
	// Logger gets the startup report; nil discards it.
	Logger *slog.Logger
}

// Server is a built MCP server and what it was built from.
type Server struct {
	// MCP is the server to run on a transport.
	MCP *mcp.Server
	// Tools are the tools it offers, catalog first.
	Tools []mcptool.Tool
	// Service is the descriptor the engine sent.
	Service *wecp.Service
	// Admin is the loaded Admin API, or nil when its tools are left out.
	Admin *admin.API
}

// New asks the engine at cfg.URL for its descriptor and builds the server:
// the WECP tools always, the Admin API tools when the server has the Admin
// API, cfg.Token can use it and cfg.NoAdmin is unset. It fails only when the
// engine cannot be reached or is not a WarpEngine; an Admin API that cannot
// be loaded is logged and left out.
func New(ctx context.Context, cfg Config) (*Server, error) {
	log := cfg.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	ua := Name
	if cfg.Version != "" {
		ua += "/" + cfg.Version
	}
	c, err := engine.New(cfg.URL, cfg.Token, ua)
	if err != nil {
		return nil, err
	}
	svc, err := c.Service(ctx)
	if err != nil {
		return nil, fmt.Errorf("WarpEngine at %s: %w", c.BaseURL, err)
	}
	log.Info("engine", "url", c.BaseURL, "version", svc.Version)

	s := &Server{Service: svc, Tools: catalog.Tools(c)}

	if !cfg.NoAdmin {
		api, err := admin.Load(ctx, c, svc)
		switch {
		case errors.Is(err, admin.ErrOff):
			log.Info("admin API: off on this server")
		case errors.Is(err, admin.ErrNoToken):
			log.Info("admin API: no token, catalog only")
		case err != nil:
			log.Warn("admin API: left out", "error", err)
		default:
			tools, err := admin.Tools(c, api.Spec, api.Base, api.Options(cfg.ReadOnly, cfg.AllowTokens))
			if err != nil {
				log.Warn("admin API: left out", "error", err)
				break
			}
			s.Admin = api
			s.Tools = append(s.Tools, tools...)
			log.Info("admin API", "token", api.Principal.String(), "tools", len(tools), "readOnly", cfg.ReadOnly)
		}
	}

	s.MCP = mcp.NewServer(&mcp.Implementation{
		Name:       Name,
		Title:      "WarpEngine",
		Version:    cfg.Version,
		WebsiteURL: c.BaseURL,
	}, &mcp.ServerOptions{Instructions: instructions(c.BaseURL, svc, s.Admin != nil), Logger: log})
	for _, t := range s.Tools {
		s.MCP.AddTool(t.Def, t.Handler)
	}
	return s, nil
}

func instructions(base string, svc *wecp.Service, withAdmin bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The WarpEngine server at %s (engine %s): a catalog of games and software with their releases and downloadable assets.\n\n", base, svc.Version)
	b.WriteString("catalog_* tools read the public catalog (WECP): catalog_search to find titles, catalog_software for one title's releases and asset paths, catalog_vocabulary and catalog_platforms for the keys the filters take, catalog_download to save an asset locally, catalog_service for the engine and its public feeds (capabilities, contract versions).")
	if withAdmin {
		b.WriteString("\n\nThe other tools are the Admin API, one tool per operation, named by the engine (software_list, release_create, …); they act with the configured token. admin_whoami says what the token may do. Softwares, releases and assets are addressed by numeric id: catalog_software and software_list give them. Changes are live on the server; deletes cannot be undone.")
	}
	return b.String()
}
