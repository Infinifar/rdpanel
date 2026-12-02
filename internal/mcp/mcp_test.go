package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// fakeCaller records calls and answers with a fixed response.
type fakeCaller struct {
	mu    sync.Mutex
	calls []Request
	resp  Response
}

func (f *fakeCaller) Call(_ context.Context, req Request) (*Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, req)
	r := f.resp
	if r.Status == 0 {
		r = Response{Status: 200, ContentType: "application/json", Body: []byte(`{"ok":true}`)}
	}
	return &r, nil
}

var admin = Principal{Username: "root", Role: "admin", Scope: "write"}

// connect starts an MCP server for p/tier on in-memory transports and
// returns a connected client session.
func connect(t *testing.T, c Caller, p Principal, tier Tier) *sdk.ClientSession {
	t.Helper()
	ctx := context.Background()
	st, ct := sdk.NewInMemoryTransports()
	srv := NewServer(c, p, Options{Tier: tier, Version: "test"})
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func listTools(t *testing.T, cs *sdk.ClientSession) map[string]*sdk.Tool {
	t.Helper()
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*sdk.Tool{}
	for _, tl := range res.Tools {
		out[tl.Name] = tl
	}
	return out
}

func callText(t *testing.T, cs *sdk.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*sdk.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String(), res.IsError
}

func TestParseTier(t *testing.T) {
	for in, want := range map[string]Tier{"": TierOff, "off": TierOff, "READ": TierRead, " write ": TierWrite, "dangerous": TierDangerous} {
		if got, err := ParseTier(in); err != nil || got != want {
			t.Errorf("ParseTier(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := ParseTier("all"); err == nil {
		t.Error("ParseTier(all) accepted")
	}
}

// TestCatalogInvariants: names are unique and valid, every tier is
// annotated consistently, and every dangerous tool demands confirm.
func TestCatalogInvariants(t *testing.T) {
	seen := map[string]bool{}
	for _, e := range catalog() {
		s := e.spec
		if seen[s.name] {
			t.Errorf("duplicate tool %s", s.name)
		}
		seen[s.name] = true
		if s.title == "" || s.desc == "" {
			t.Errorf("%s: title and description required", s.name)
		}
		switch s.tier {
		case TierRead:
			if s.method != http.MethodGet && !strings.Contains(s.desc, "Dry run") {
				t.Errorf("%s: read tool with method %s that is not a dry run", s.name, s.method)
			}
		case TierWrite:
			if s.method == http.MethodGet || s.method == http.MethodDelete {
				t.Errorf("%s: write tool with method %s", s.name, s.method)
			}
		case TierDangerous:
			if s.confirm == "" {
				t.Errorf("%s: dangerous tool without confirm", s.name)
			}
			if !strings.HasPrefix(s.description(), "[DANGEROUS] ") {
				t.Errorf("%s: description not marked", s.name)
			}
		default:
			t.Errorf("%s: no tier", s.name)
		}
	}

	cs := connect(t, &fakeCaller{}, admin, TierDangerous)
	tools := listTools(t, cs)
	if len(tools) != len(catalog()) {
		t.Fatalf("listed %d of %d tools", len(tools), len(catalog()))
	}
	for _, e := range catalog() {
		tl := tools[e.spec.name]
		a := tl.Annotations
		if a == nil || a.DestructiveHint == nil {
			t.Fatalf("%s: annotations missing", tl.Name)
		}
		if a.ReadOnlyHint != (e.spec.tier == TierRead) || *a.DestructiveHint != (e.spec.tier == TierDangerous) {
			t.Errorf("%s: readOnly=%v destructive=%v for tier %v", tl.Name, a.ReadOnlyHint, *a.DestructiveHint, e.spec.tier)
		}
		if e.spec.tier == TierDangerous {
			schema, _ := json.Marshal(tl.InputSchema)
			var s struct {
				Required []string `json:"required"`
			}
			_ = json.Unmarshal(schema, &s)
			if !slices.Contains(s.Required, "confirm") {
				t.Errorf("%s: confirm is not a required argument: %s", tl.Name, schema)
			}
		}
	}
}

func TestToolSelection(t *testing.T) {
	has := func(names []string, n string) bool { return slices.Contains(names, n) }

	read := ToolNames(admin, TierRead)
	if !has(read, "list_devices") || !has(read, "test_acl") || has(read, "update_device") || has(read, "delete_device") {
		t.Errorf("read tier: %v", read)
	}
	write := ToolNames(admin, TierWrite)
	if !has(write, "update_device") || has(write, "delete_device") || has(write, "set_user_access") {
		t.Errorf("write tier: %v", write)
	}
	all := ToolNames(admin, TierDangerous)
	if !has(all, "delete_device") || !has(all, "hbbs_console") || len(all) != len(catalog()) {
		t.Errorf("dangerous tier: %d of %d", len(all), len(catalog()))
	}
	if n := ToolNames(admin, TierOff); len(n) != 0 {
		t.Errorf("off tier: %v", n)
	}

	// A read-only token gets GET tools only, whatever the tier.
	ro := ToolNames(Principal{Username: "a", Role: "admin", Scope: "read"}, TierDangerous)
	for _, n := range ro {
		for _, e := range catalog() {
			if e.spec.name == n && e.spec.method != http.MethodGet {
				t.Errorf("read-only token offered %s (%s)", n, e.spec.method)
			}
		}
	}
	if !has(ro, "list_devices") || has(ro, "test_acl") {
		t.Errorf("read-only token: %v", ro)
	}

	// The user role sees no admin-only tools.
	user := ToolNames(Principal{Username: "u", Role: "user", Scope: "write"}, TierDangerous)
	for _, n := range []string{"list_users", "server_health", "delete_user", "hbbs_console", "audit_admin"} {
		if has(user, n) {
			t.Errorf("user role offered %s", n)
		}
	}
	for _, n := range []string{"whoami", "list_devices", "update_device", "list_address_books", "delete_address_book_entry"} {
		if !has(user, n) {
			t.Errorf("user role misses %s", n)
		}
	}
}

func TestConfirmGuard(t *testing.T) {
	fc := &fakeCaller{}
	cs := connect(t, fc, admin, TierDangerous)

	text, isErr := callText(t, cs, "delete_device", map[string]any{"device_id": 42, "confirm": "24"})
	if !isErr || !strings.Contains(text, "confirm") {
		t.Fatalf("wrong confirm: %v %s", isErr, text)
	}
	if _, isErr = callText(t, cs, "delete_device", map[string]any{"device_id": 42}); !isErr {
		t.Fatal("missing confirm accepted")
	}
	if len(fc.calls) != 0 {
		t.Fatalf("API called without confirmation: %+v", fc.calls)
	}
	if text, isErr = callText(t, cs, "delete_device", map[string]any{"device_id": 42, "confirm": "42"}); isErr {
		t.Fatalf("confirmed delete: %s", text)
	}
	if len(fc.calls) != 1 || fc.calls[0].Method != http.MethodDelete || fc.calls[0].Path != "/devices/42" {
		t.Fatalf("calls: %+v", fc.calls)
	}

	if _, isErr = callText(t, cs, "apply_acl_policy", map[string]any{"policy": "{}", "confirm": "yes"}); !isErr {
		t.Fatal("apply_acl_policy without confirm=apply accepted")
	}
	if _, isErr = callText(t, cs, "bulk_devices", map[string]any{"device_ids": []int{1, 2}, "action": "delete", "confirm": "kick"}); !isErr {
		t.Fatal("bulk delete confirmed as kick accepted")
	}
	if len(fc.calls) != 1 {
		t.Fatalf("API called without confirmation: %+v", fc.calls[1:])
	}
}

func TestRequestBuilding(t *testing.T) {
	fc := &fakeCaller{}
	cs := connect(t, fc, admin, TierWrite)
	callText(t, cs, "list_devices", map[string]any{"online": false, "q": "web", "page_size": 9999})
	callText(t, cs, "update_device", map[string]any{"device_id": 7, "alias": "kiosk", "owner_user_id": 0})
	callText(t, cs, "create_user", map[string]any{"username": "bob", "email": "b@example.test"})
	if text, isErr := callText(t, cs, "update_user", map[string]any{"user_id": 3}); !isErr || !strings.Contains(text, "nothing to change") {
		t.Fatalf("empty patch: %v %s", isErr, text)
	}
	if len(fc.calls) != 3 {
		t.Fatalf("calls: %+v", fc.calls)
	}
	if q := fc.calls[0].Query; q.Get("online") != "false" || q.Get("q") != "web" || q.Get("page_size") != "500" {
		t.Errorf("list_devices query: %v", q)
	}
	b, _ := json.Marshal(fc.calls[1].Body)
	if fc.calls[1].Method != http.MethodPatch || string(b) != `{"alias":"kiosk","owner_user_id":null}` {
		t.Errorf("update_device: %s %s", fc.calls[1].Method, b)
	}
	b, _ = json.Marshal(fc.calls[2].Body)
	if !strings.Contains(string(b), `"role":"user"`) || strings.Contains(string(b), "password") {
		t.Errorf("create_user body: %s", b)
	}
}

func TestAPIErrorsBecomeToolErrors(t *testing.T) {
	fc := &fakeCaller{resp: Response{Status: 403, ContentType: "application/json",
		Body: []byte(`{"error":{"code":"insufficient_scope","message":"this API token is read-only"}}`)}}
	cs := connect(t, fc, admin, TierWrite)
	text, isErr := callText(t, cs, "create_user_group", map[string]any{"name": "ops"})
	if !isErr || !strings.Contains(text, "403 insufficient_scope") {
		t.Fatalf("%v %s", isErr, text)
	}

	fc.resp = Response{Status: 200, ContentType: "text/csv", Body: []byte("a,b")}
	if text, isErr = callText(t, cs, "dashboard", nil); !isErr || !strings.Contains(text, "not JSON") {
		t.Fatalf("non-JSON: %v %s", isErr, text)
	}
	fc.resp = Response{Status: 204}
	if text, isErr = callText(t, cs, "update_device", map[string]any{"device_id": 1, "note": "x"}); isErr || !strings.Contains(text, `"ok":true`) {
		t.Fatalf("204: %v %s", isErr, text)
	}
}

func TestRedactJSON(t *testing.T) {
	in := `{"user":{"username":"a","password":"hunter2","has_password":true,"token_pending":false},
		"items":[{"token":"abc","token_prefix":"rdp_7Hq2","client_secret":"s3","smtp_password":"p","public_key":"PUB",
		"note":"key rdp_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789abcd here","password":""}],"csrf_token":"c","n":5}`
	out := string(RedactJSON([]byte(in)))
	for _, leak := range []string{"hunter2", `"abc"`, "s3", `"p"`, `"c"`, "ABCDEFGHIJ"} {
		if strings.Contains(out, leak) {
			t.Errorf("leaked %s: %s", leak, out)
		}
	}
	for _, keep := range []string{`"has_password":true`, `"token_pending":false`, `"token_prefix":"rdp_7Hq2"`, `"public_key":"PUB"`, `"n":5`, `"password":""`} {
		if !strings.Contains(out, keep) {
			t.Errorf("lost %s: %s", keep, out)
		}
	}
	if got := string(RedactJSON([]byte("plain rdp_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789abcd"))); strings.Contains(got, "ABCDEFGHIJ") {
		t.Errorf("non-JSON token leaked: %s", got)
	}
}

func TestAPIGetPath(t *testing.T) {
	ok := map[string]string{"/devices/42": "/devices/42", "/api/v1/admin/relays/3/usage": "/relays/3/usage", " /dashboard ": "/dashboard"}
	for in, want := range ok {
		if got, err := checkAPIGetPath(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"devices", "/devices?q=1", "/../auth/me", "/webclient/credentials/123", "/server/logs/stream",
		"/clients/windows/x64", "/auth/me", "/me/security/totp/enroll", "/events", "//evil", "/devices/%2e%2e"} {
		if _, err := checkAPIGetPath(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestNewHTTPCaller(t *testing.T) {
	c, err := NewHTTPCaller("https://panel.example.test/sub/api/v1/admin/", "rdp_x", "ua")
	if err != nil || c.Base.String() != "https://panel.example.test/sub" {
		t.Fatalf("%v %v", c, err)
	}
	for _, bad := range []string{"ftp://x", "panel.example.test", "https://u:p@x", "https://x/?a=1"} {
		if _, err := NewHTTPCaller(bad, "rdp_x", ""); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, err := NewHTTPCaller("https://x", " ", ""); err == nil {
		t.Error("empty token accepted")
	}
}
