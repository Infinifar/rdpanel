package mcp

import (
	"net/http"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// HTTPOptions configure NewHTTPHandler.
type HTTPOptions struct {
	Tier    Tier
	Version string
	// Panel returns the panel's root handler; tool calls are served by it
	// in-process with the MCP request's credentials.
	Panel func() http.Handler
	// Principal returns who authenticated the request. The handler must be
	// mounted behind middleware that admits only personal API tokens, so it
	// is never called for an anonymous request.
	Principal func(*http.Request) (Principal, bool)
}

// NewHTTPHandler serves MCP over streamable HTTP (stateless, JSON responses)
// for the panel-hosted endpoint. Each HTTP request gets a server built for
// its own token, so tools/list reflects that token's role and scope.
func NewHTTPHandler(o HTTPOptions) http.Handler {
	return sdk.NewStreamableHTTPHandler(func(r *http.Request) *sdk.Server {
		p, ok := o.Principal(r)
		if !ok {
			return nil
		}
		return NewServer(&HandlerCaller{Handler: o.Panel(), From: r}, p, Options{Tier: o.Tier, Version: o.Version})
	}, &sdk.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
		// Requests are authenticated with an Authorization header that a
		// browser never adds cross-site, so DNS rebinding gains nothing; the
		// check would instead reject every request a local reverse proxy
		// forwards with the public Host.
		DisableLocalhostProtection: true,
	})
}
