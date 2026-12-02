package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bropines/rdpanel/internal/buildinfo"
	"github.com/bropines/rdpanel/internal/config"
	"github.com/bropines/rdpanel/internal/mcp"
)

// cmdMCP runs the MCP server on stdio against a (remote) panel's admin API:
//
//	rdpanel mcp [--url URL] [--token-file FILE] [--allow-write] [--allow-dangerous]
//
// The token comes from RDPANEL_TOKEN or --token-file, never from a flag
// (process lists show flags). Diagnostics go to stderr; stdout carries the
// protocol only.
func cmdMCP(ctx context.Context, args []string, env config.LookupFunc, stdio Stdio) error {
	fs := newFlagSet("mcp", stdio)
	rawURL := fs.String("url", "", "panel URL, e.g. https://desk-admin.example.com (default $RDPANEL_URL)")
	tokenFile := fs.String("token-file", "", "file holding the API token (default $RDPANEL_TOKEN)")
	allowWrite := fs.Bool("allow-write", false, "also offer tools that create and change data")
	allowDangerous := fs.Bool("allow-dangerous", false, "also offer deletions, 2FA/session resets, kicks, hbbs console and settings/policy changes (implies --allow-write)")
	pos, err := parseInterspersed(fs, args)
	if err != nil {
		return usageErr(err)
	}
	if len(pos) > 0 {
		return fmt.Errorf("%w: mcp takes no positional arguments", errUsage)
	}
	if *rawURL == "" {
		*rawURL, _ = env("RDPANEL_URL")
	}
	if strings.TrimSpace(*rawURL) == "" {
		return fmt.Errorf("%w: panel URL missing: pass --url or set RDPANEL_URL", errUsage)
	}
	token, err := mcpToken(env, *tokenFile)
	if err != nil {
		return err
	}
	tier := mcp.TierRead
	switch {
	case *allowDangerous:
		tier = mcp.TierDangerous
	case *allowWrite:
		tier = mcp.TierWrite
	}

	info := buildinfo.Get()
	caller, err := mcp.NewHTTPCaller(*rawURL, token, "rdpanel-mcp/"+info.Version)
	if err != nil {
		return err
	}
	p, err := mcp.Whoami(ctx, caller)
	if err != nil {
		var apiErr *mcp.APIError
		if errors.As(err, &apiErr) && apiErr.Status == 401 {
			return fmt.Errorf("the panel refused the API token (expired, revoked, or not reachable on this host): %w", err)
		}
		return fmt.Errorf("checking the API token: %w", err)
	}
	names := mcp.ToolNames(p, tier)
	scope := p.Scope
	if scope == "" {
		scope = "unknown"
	}
	fmt.Fprintf(stdio.Err, "rdpanel mcp: %s as %s (role %s, token %s), tier %s, %d tools\n",
		caller.Base.Redacted(), p.Username, p.Role, scope, tier, len(names))

	srv := mcp.NewServer(caller, p, mcp.Options{Tier: tier, Version: info.Version})
	return srv.Run(ctx, &sdk.IOTransport{Reader: readCloser(stdio.In), Writer: writeCloser(stdio.Out)})
}

// mcpToken reads the API token from --token-file or RDPANEL_TOKEN.
func mcpToken(env config.LookupFunc, file string) (string, error) {
	if file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return "", fmt.Errorf("reading the token file: %w", err)
		}
		if t := strings.TrimSpace(string(b)); t != "" {
			return t, nil
		}
		return "", errors.New("the token file is empty")
	}
	if t, _ := env("RDPANEL_TOKEN"); strings.TrimSpace(t) != "" {
		return strings.TrimSpace(t), nil
	}
	return "", fmt.Errorf("%w: API token missing: set RDPANEL_TOKEN or pass --token-file (create one in the panel: Profile → API tokens)", errUsage)
}

type nopReadCloser struct{ io.Reader }

func (nopReadCloser) Close() error { return nil }

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

func readCloser(r io.Reader) io.ReadCloser {
	if rc, ok := r.(io.ReadCloser); ok {
		return rc
	}
	return nopReadCloser{r}
}

func writeCloser(w io.Writer) io.WriteCloser {
	if wc, ok := w.(io.WriteCloser); ok {
		return wc
	}
	return nopWriteCloser{w}
}
