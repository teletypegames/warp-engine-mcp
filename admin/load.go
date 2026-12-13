package admin

import (
	"git.teletypegames.org/libs/ttg-go/wecp"

	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.teletypegames.org/engines/warp-engine-mcp/engine"
)

// ErrOff is returned by [Load] when the server has no Admin API: the host
// leaves it off, or the engine predates WarpEngine 1.0.
var ErrOff = errors.New("the server has no Admin API")

// ErrNoToken is returned by [Load] when there is no token to call the Admin
// API with.
var ErrNoToken = errors.New("no token: the Admin API needs an application token with admin scopes")

// API is a loaded Admin API: its document, its address and who the token is.
type API struct {
	// Spec is the OpenAPI document of the server.
	Spec *Spec
	// Base is the address the operation paths are under, on the configured host.
	Base string
	// Principal is the token as admin_whoami describes it, or nil when the
	// document has no admin_whoami.
	Principal *Principal
}

// Principal is what admin_whoami says about the token.
type Principal struct {
	// Label is the token's name.
	Label string `json:"label"`
	// Scopes are the scopes it holds: admin:read, admin:write, admin:tokens, sync:pair.
	Scopes []string `json:"scopes"`
	// Resources are the Admin API resources it may use on this server.
	Resources []string `json:"resources"`
	// ReadOnly says the host serves the Admin API read-only.
	ReadOnly bool `json:"readOnly"`
}

// Load reads the Admin API that svc announces: its OpenAPI document, then
// admin_whoami with c's token. It returns [ErrOff] when svc has no admin
// block and [ErrNoToken] when c has no token. Every URL the server hands out
// is moved onto c's host (see [engine.Client.Rebase]).
func Load(ctx context.Context, c *engine.Client, svc *wecp.Service) (*API, error) {
	if svc == nil || svc.Admin == nil || svc.Admin.OpenAPIURL == "" {
		return nil, ErrOff
	}
	if c.Token == "" {
		return nil, ErrNoToken
	}
	res, err := c.Do(ctx, engine.Request{URL: c.Rebase(svc.Admin.OpenAPIURL)})
	if err != nil {
		return nil, fmt.Errorf("Admin API document: %w", err)
	}
	spec, err := ParseSpec(res.Body)
	if err != nil {
		return nil, err
	}
	base := spec.ServerURL()
	if base == "" {
		base = svc.Admin.URL
	}
	api := &API{Spec: spec, Base: c.Rebase(base)}

	if op := spec.Find(WhoAmI); op != nil {
		var me struct {
			Data Principal `json:"data"`
		}
		if err := c.GetJSON(ctx, api.Base+op.Path, nil, &me); err != nil {
			return nil, fmt.Errorf("%s: %w", WhoAmI, err)
		}
		api.Principal = &me.Data
	}
	return api, nil
}

// Options returns the [Options] that offer what the token may run, adding
// readOnly and allowTokens.
func (a *API) Options(readOnly, allowTokens bool) Options {
	opt := Options{ReadOnly: readOnly, AllowTokens: allowTokens}
	if a.Principal != nil {
		opt.Scopes = a.Principal.Scopes
		if opt.Scopes == nil {
			opt.Scopes = []string{}
		}
	}
	return opt
}

// String describes the principal for a log line.
func (p *Principal) String() string {
	if p == nil {
		return "unknown token"
	}
	b, _ := json.Marshal(p.Scopes)
	return fmt.Sprintf("%q with scopes %s", p.Label, b)
}
