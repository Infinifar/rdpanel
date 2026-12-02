package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// AdminPrefix is where the admin API lives; tool paths are relative to it.
const AdminPrefix = "/api/v1/admin"

// maxResponseBytes caps what one API call may return to a tool. Larger
// bodies are refused rather than truncated mid-JSON.
const maxResponseBytes = 4 << 20

// callTimeout bounds one admin API call made by a tool.
const callTimeout = 30 * time.Second

// Request is one admin API call. Path is relative to AdminPrefix and must
// start with "/".
type Request struct {
	Method string
	Path   string
	Query  url.Values
	Body   any // marshalled as JSON when non-nil
}

// Response is the raw answer of the admin API.
type Response struct {
	Status      int
	ContentType string
	Body        []byte
}

// Caller performs admin API calls with the credentials of the MCP client:
// the API token from the environment (stdio) or from the HTTP request
// (panel-hosted endpoint). The panel enforces role and token scope; the MCP
// layer never adds rights.
type Caller interface {
	Call(ctx context.Context, req Request) (*Response, error)
}

// APIError is a non-2xx answer of the admin API, in the panel's
// {"error":{"code","message"}} shape when available.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	msg := e.Message
	if msg == "" {
		msg = http.StatusText(e.Status)
	}
	if e.Code != "" {
		return fmt.Sprintf("panel API %d %s: %s", e.Status, e.Code, msg)
	}
	return fmt.Sprintf("panel API %d: %s", e.Status, msg)
}

// asAPIError converts a non-2xx response into an *APIError.
func asAPIError(resp *Response) error {
	if resp.Status >= 200 && resp.Status < 300 {
		return nil
	}
	e := &APIError{Status: resp.Status}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(resp.Body, &body) == nil {
		e.Code, e.Message = body.Error.Code, body.Error.Message
	}
	return e
}

// newHTTPRequest builds the *http.Request for req against base (scheme and
// host, optionally a path prefix such as "https://panel.example.com/sub").
func newHTTPRequest(ctx context.Context, base *url.URL, req Request) (*http.Request, error) {
	if !strings.HasPrefix(req.Path, "/") {
		return nil, fmt.Errorf("admin API path %q must start with /", req.Path)
	}
	u := *base
	u.Path = strings.TrimRight(base.Path, "/") + AdminPrefix + req.Path
	u.RawPath = ""
	u.RawQuery = req.Query.Encode()
	var body io.Reader
	if req.Body != nil {
		b, err := json.Marshal(req.Body)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
	}
	method := req.Method
	if method == "" {
		method = http.MethodGet
	}
	hr, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Accept", "application/json")
	if req.Body != nil {
		hr.Header.Set("Content-Type", "application/json")
	}
	return hr, nil
}

// readBody reads at most maxResponseBytes of r.
func readBody(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxResponseBytes {
		return nil, fmt.Errorf("admin API response exceeds %d MiB; narrow the query (filters, page_size)", maxResponseBytes>>20)
	}
	return b, nil
}

// HTTPCaller calls a remote panel over HTTP(S) with a personal API token
// (the stdio `rdpanel mcp` mode).
type HTTPCaller struct {
	Base      *url.URL
	Token     string
	Client    *http.Client
	UserAgent string
}

// NewHTTPCaller validates rawURL (http or https, no query) and returns a
// caller for it.
func NewHTTPCaller(rawURL, token, userAgent string) (*HTTPCaller, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("panel URL: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("panel URL must be http(s)://host[:port][/prefix]")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, errors.New("panel URL must not carry a query, fragment or credentials")
	}
	u.Path = strings.TrimSuffix(strings.TrimRight(u.Path, "/"), AdminPrefix)
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, errors.New("no API token: set RDPANEL_TOKEN or --token-file")
	}
	return &HTTPCaller{
		Base:      u,
		Token:     token,
		Client:    &http.Client{Timeout: callTimeout},
		UserAgent: userAgent,
	}, nil
}

// Call implements Caller.
func (c *HTTPCaller) Call(ctx context.Context, req Request) (*Response, error) {
	hr, err := newHTTPRequest(ctx, c.Base, req)
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Authorization", "Bearer "+c.Token)
	if c.UserAgent != "" {
		hr.Header.Set("User-Agent", c.UserAgent)
	}
	resp, err := c.Client.Do(hr)
	if err != nil {
		// url.Error repeats the URL, which is fine (no token in it).
		return nil, err
	}
	defer resp.Body.Close()
	b, err := readBody(resp.Body)
	if err != nil {
		return nil, err
	}
	return &Response{Status: resp.StatusCode, ContentType: resp.Header.Get("Content-Type"), Body: b}, nil
}

// HandlerCaller calls the panel's own HTTP handler in-process (the
// panel-hosted MCP endpoint). Every call carries the credentials and the
// client address of the MCP HTTP request it serves, so the admin API sees
// the same caller as a direct request: same token, role, scope, rate limits,
// audit IP and host.
type HandlerCaller struct {
	Handler http.Handler
	// From is the incoming MCP HTTP request.
	From *http.Request
}

// forwardedHeaders are copied from the MCP request to each admin API call.
var forwardedHeaders = []string{
	"Authorization", "User-Agent", "X-Forwarded-For", "X-Real-IP", "X-Forwarded-Proto",
	"X-Forwarded-Host", "Forwarded", "CF-Connecting-IP", "True-Client-IP", "Fly-Client-IP",
}

// Call implements Caller.
func (c *HandlerCaller) Call(ctx context.Context, req Request) (*Response, error) {
	// The tool context may descend from the MCP request and carry its
	// values (session, deferred token scope, chi routing). The admin API
	// call must be a fresh request authenticated on its own, so it gets a
	// context without any of them, cancelled together with the tool call.
	inner, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	stop := context.AfterFunc(ctx, cancel)
	defer stop()
	ctx = inner
	base := &url.URL{Scheme: "http", Host: c.From.Host}
	if c.From.TLS != nil {
		base.Scheme = "https"
	}
	hr, err := newHTTPRequest(ctx, base, req)
	if err != nil {
		return nil, err
	}
	hr.RemoteAddr = c.From.RemoteAddr
	hr.Host = c.From.Host
	hr.TLS = c.From.TLS
	hr.RequestURI = hr.URL.RequestURI()
	for _, h := range forwardedHeaders {
		if v := c.From.Header.Values(h); len(v) > 0 {
			hr.Header[h] = append([]string(nil), v...)
		}
	}
	rec := newRecorder()
	c.Handler.ServeHTTP(rec, hr)
	if rec.overflow {
		return nil, fmt.Errorf("admin API response exceeds %d MiB; narrow the query (filters, page_size)", maxResponseBytes>>20)
	}
	return &Response{Status: rec.status, ContentType: rec.header.Get("Content-Type"), Body: rec.body.Bytes()}, nil
}

// recorder is a minimal http.ResponseWriter that keeps at most
// maxResponseBytes of the body.
type recorder struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	overflow bool
	wrote    bool
}

func newRecorder() *recorder { return &recorder{header: http.Header{}, status: http.StatusOK} }

func (r *recorder) Header() http.Header { return r.header }

func (r *recorder) WriteHeader(code int) {
	if !r.wrote {
		r.status, r.wrote = code, true
	}
}

func (r *recorder) Write(p []byte) (int, error) {
	r.wrote = true
	if r.body.Len()+len(p) > maxResponseBytes {
		r.overflow = true
		return 0, errors.New("response too large")
	}
	return r.body.Write(p)
}

// isJSON reports whether a Content-Type is JSON.
func isJSON(ct string) bool {
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return false
	}
	return mt == "application/json" || strings.HasSuffix(mt, "+json")
}
