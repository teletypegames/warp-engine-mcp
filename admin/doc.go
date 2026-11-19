// Package admin makes MCP tools of the WarpEngine Admin API from its OpenAPI
// 3.1 document, so the tools follow the server rather than this program.
//
// [Load] reads the document the /api/service descriptor points at, then asks
// admin_whoami who the token is. [Tools] makes one tool of each operation the
// [Options] allow:
//
//	svc, _ := c.Service(ctx)
//	api, err := admin.Load(ctx, c, svc)  // ErrOff, ErrNoToken or a refused token
//	tools, err := admin.Tools(c, api.Spec, api.Base, api.Options(false, false))
//
// # The tools
//
// A tool is named by the operation's operationId, titled by its summary, and
// described by summary, description, verb, path and the scope it needs. Its
// input schema is one object of the path parameters, the query parameters and
// the body fields, $refs resolved; the path parameters and the required ones
// are required, and no other argument is accepted. The MCP hints follow the
// verb: GET is read-only, DELETE destructive, everything but POST idempotent.
//
// # A call
//
// Path parameters are filled into the path, query parameters go to the query
// string, and the body fields make the JSON body; a field given as null is
// sent as null. An operation that only takes multipart form data gets a local
// file path in each binary field, and the file is uploaded under its own
// name. A JSON answer comes back as the tool's text; a 204 as
// {"status":204,"done":true}; a status of 400 or more as an error result with
// the status and the server's error JSON, so the model can correct the call.
//
// # Scopes
//
// [Options.Scopes] leaves out the operations whose x-required-scope the
// token lacks; one without a scope (admin_whoami) is open to any admin token.
// [Options.ReadOnly] leaves out everything but GET. The token operations
// (scope admin:tokens) are left out unless [Options.AllowTokens] is set, as
// the engine's own MCP endpoint does: a token they create or rotate would
// land in the model's context.
package admin
