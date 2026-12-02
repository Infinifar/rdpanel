package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bropines/rdpanel/internal/adminapi"
	"github.com/bropines/rdpanel/internal/mcp"
)

// TestMCPHandlerCallerRechecksScope: the MCP endpoint defers the read-only
// scope check (all MCP messages are POSTs), but the admin API calls its
// tools make are fresh requests: a read-only token still cannot write, even
// when the tool context descends from the deferred MCP request.
func TestMCPHandlerCallerRechecksScope(t *testing.T) {
	f := newMCPFixture(t, nil)
	from := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", nil)
	from.RemoteAddr = "127.0.0.1:1"
	from.Header.Set("Authorization", "Bearer "+f.adminRO)

	var deferred context.Context
	adminapi.DeferTokenScope(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		deferred = r.Context()
	})).ServeHTTP(httptest.NewRecorder(), from)

	c := &mcp.HandlerCaller{Handler: f.a.Handler(), From: from}
	resp, err := c.Call(deferred, mcp.Request{Method: http.MethodPost, Path: "/user-groups", Body: map[string]any{"name": "x"}})
	if err != nil || resp.Status != http.StatusForbidden {
		t.Fatalf("write with a read-only token: %v %+v", err, resp)
	}
	resp, err = c.Call(deferred, mcp.Request{Method: http.MethodGet, Path: "/user-groups"})
	if err != nil || resp.Status != http.StatusOK {
		t.Fatalf("read: %v %+v", err, resp)
	}
}
