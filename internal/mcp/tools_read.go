package mcp

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// query collects optional query parameters.
type query url.Values

func (q query) str(k, v string) query {
	if v = strings.TrimSpace(v); v != "" {
		url.Values(q).Set(k, v)
	}
	return q
}

func (q query) i64(k string, v *int64) query {
	if v != nil {
		url.Values(q).Set(k, strconv.FormatInt(*v, 10))
	}
	return q
}

func (q query) num(k string, v int) query {
	if v != 0 {
		url.Values(q).Set(k, strconv.Itoa(v))
	}
	return q
}

func (q query) boolean(k string, v *bool) query {
	if v != nil {
		url.Values(q).Set(k, strconv.FormatBool(*v))
	}
	return q
}

func (q query) list(k string, vs []string) query {
	for _, v := range vs {
		if v = strings.TrimSpace(v); v != "" {
			url.Values(q).Add(k, v)
		}
	}
	return q
}

// paging is the page/page_size pair of list endpoints.
type paging struct {
	Page     int `json:"page,omitempty" jsonschema:"page number, from 1 (default 1)"`
	PageSize int `json:"page_size,omitempty" jsonschema:"items per page, 1-500 (default 50)"`
}

func (p paging) query() query {
	size := p.PageSize
	if size <= 0 {
		size = 50
	}
	if size > 500 {
		size = 500
	}
	return query{}.num("page", p.Page).num("page_size", size)
}

// timeRange filters audit-like lists.
type timeRange struct {
	From string `json:"from,omitempty" jsonschema:"only entries at or after this RFC 3339 time"`
	To   string `json:"to,omitempty" jsonschema:"only entries before this RFC 3339 time"`
}

func (t timeRange) apply(q query) query { return q.str("from", t.From).str("to", t.To) }

type noArgs struct{}

type deviceRef struct {
	DeviceID int64 `json:"device_id" jsonschema:"internal device id (from list_devices), not the RustDesk ID"`
}

type userRef struct {
	UserID int64 `json:"user_id" jsonschema:"user id (from list_users or lookup_users)"`
}

type bookRef struct {
	BookID int64 `json:"book_id" jsonschema:"address book id (from list_address_books)"`
}

type idRef struct {
	ID int64 `json:"id" jsonschema:"object id"`
}

func get(path string, q query) (Request, error) {
	return Request{Method: http.MethodGet, Path: path, Query: url.Values(q)}, nil
}

// apiGetDenied are admin API paths api_get refuses: secrets, binary
// downloads and endless streams.
var apiGetDenied = []string{
	"/webclient/", "/server/logs/stream", "/server/logs/download", "/clients/",
	"/branding/logo", "/devices/export.csv", "/me/security/", "/me/api-tokens", "/auth/",
	"/events", "/openapi",
}

// checkAPIGetPath validates an api_get path.
func checkAPIGetPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	p = strings.TrimPrefix(p, AdminPrefix)
	if !strings.HasPrefix(p, "/") {
		return "", errors.New("path must start with / (relative to /api/v1/admin), e.g. /devices/42")
	}
	if strings.ContainsAny(p, "?#\\%") || strings.Contains(p, "..") || strings.Contains(p, "//") {
		return "", errors.New("path must be a plain path: no query (use the query argument), fragment, escapes or \"..\" segments")
	}
	for _, d := range apiGetDenied {
		if p == strings.TrimSuffix(d, "/") || strings.HasPrefix(p, d) {
			return "", fmt.Errorf("path %s is not available through api_get (secrets, downloads or streams)", p)
		}
	}
	return p, nil
}

func readTools() []toolEntry {
	return []toolEntry{
		def(toolSpec{name: "whoami", title: "Who am I",
			desc: "The panel user the API token acts as: username, role, 2FA state, and the token's access (api_token_scope)."},
			func(noArgs) (Request, error) { return get("/auth/me", nil) }),
		def(toolSpec{name: "about", title: "Panel version",
			desc: "Panel version, bundled hbbs/hbbr source and the release update check."},
			func(noArgs) (Request, error) { return get("/about", nil) }),
		def(toolSpec{name: "dashboard", title: "Dashboard",
			desc: "Overview counters (devices, online, users, connections), 24 h series and server health."},
			func(noArgs) (Request, error) { return get("/dashboard", nil) }),
		def(toolSpec{name: "server_health", title: "hbbs/hbbr health", admin: true,
			desc: "hbbs (ID/rendezvous) and hbbr (relay) reachability over the loopback admin channel, versions, presence source."},
			func(noArgs) (Request, error) { return get("/server/health", nil) }),

		// Devices.
		def(toolSpec{name: "list_devices", title: "List devices",
			desc: "List devices with online status, owner, group, OS and client version (admins see all, users their own)."},
			func(in struct {
				paging
				Q           string `json:"q,omitempty" jsonschema:"search in RustDesk ID, hostname, alias, owner"`
				Online      *bool  `json:"online,omitempty" jsonschema:"only online (true) or offline (false) devices"`
				Owner       string `json:"owner,omitempty" jsonschema:"owner user id, me (the caller) or none (unassigned)"`
				DeviceGroup string `json:"device_group,omitempty" jsonschema:"device group id or none"`
				OS          string `json:"os,omitempty" jsonschema:"OS family as listed by device_facets"`
				Version     string `json:"version,omitempty" jsonschema:"RustDesk client version, e.g. 1.4.2"`
				SeenAfter   string `json:"seen_after,omitempty" jsonschema:"only devices seen at or after this RFC 3339 time"`
				Sort        string `json:"sort,omitempty" jsonschema:"rustdesk_id, hostname, alias, os, client_version, last_seen_at, created_at or online; prefix - for descending"`
			}) (Request, error) {
				return get("/devices", in.paging.query().str("q", in.Q).boolean("online", in.Online).
					str("owner", in.Owner).str("device_group", in.DeviceGroup).str("os", in.OS).
					str("version", in.Version).str("seen_after", in.SeenAfter).str("sort", in.Sort))
			}),
		def(toolSpec{name: "get_device", title: "Device detail",
			desc: "One device with its recent connections."},
			func(in deviceRef) (Request, error) { return get(fmt.Sprintf("/devices/%d", in.DeviceID), nil) }),
		def(toolSpec{name: "device_facets", title: "Device OS and versions",
			desc: "Distinct OS families and client versions with device counts."},
			func(noArgs) (Request, error) { return get("/devices/facets", nil) }),

		// Users and groups.
		def(toolSpec{name: "list_users", title: "List users", admin: true,
			desc: "List panel users with role, status, group, 2FA state and last login."},
			func(in struct {
				paging
				Q           string `json:"q,omitempty" jsonschema:"search in username, display name, e-mail"`
				Role        string `json:"role,omitempty" jsonschema:"admin or user"`
				Status      string `json:"status,omitempty" jsonschema:"active or disabled"`
				UserGroupID *int64 `json:"user_group_id,omitempty" jsonschema:"only members of this user group"`
				Sort        string `json:"sort,omitempty" jsonschema:"username, created_at, last_login_at or role; prefix - for descending"`
			}) (Request, error) {
				return get("/users", in.paging.query().str("q", in.Q).str("role", in.Role).
					str("status", in.Status).i64("user_group_id", in.UserGroupID).str("sort", in.Sort))
			}),
		def(toolSpec{name: "get_user", title: "User detail", admin: true,
			desc: "One user: profile, role, status, group, 2FA and login methods."},
			func(in userRef) (Request, error) { return get(fmt.Sprintf("/users/%d", in.UserID), nil) }),
		def(toolSpec{name: "list_user_sessions", title: "User sessions", admin: true,
			desc: "Active panel sessions and RustDesk client tokens of a user (IP, user agent, device, last use)."},
			func(in userRef) (Request, error) { return get(fmt.Sprintf("/users/%d/sessions", in.UserID), nil) }),
		def(toolSpec{name: "list_user_api_tokens", title: "User API tokens", admin: true,
			desc: "Personal API tokens of a user: name, access, prefix, expiry, last use (never the secret)."},
			func(in userRef) (Request, error) { return get(fmt.Sprintf("/users/%d/api-tokens", in.UserID), nil) }),
		def(toolSpec{name: "lookup_users", title: "Find users by name",
			desc: "Minimal user directory (id, username, display name) to resolve names to ids."},
			func(in struct {
				Q string `json:"q,omitempty" jsonschema:"part of a username or display name"`
			}) (Request, error) {
				return get("/lookup/users", query{}.str("q", in.Q))
			}),
		def(toolSpec{name: "lookup_user_groups", title: "Find user groups by name",
			desc: "Minimal user-group directory (id, name) to resolve names to ids."},
			func(in struct {
				Q string `json:"q,omitempty" jsonschema:"part of a group name"`
			}) (Request, error) {
				return get("/lookup/user-groups", query{}.str("q", in.Q))
			}),
		def(toolSpec{name: "list_user_groups", title: "List user groups", admin: true,
			desc: "User groups with visibility, share-link permission and member count."},
			func(in struct {
				paging
				Q    string `json:"q,omitempty" jsonschema:"search in the name"`
				Sort string `json:"sort,omitempty" jsonschema:"name, member_count or created_at; prefix - for descending"`
			}) (Request, error) {
				return get("/user-groups", in.paging.query().str("q", in.Q).str("sort", in.Sort))
			}),
		def(toolSpec{name: "list_device_groups", title: "List device groups", admin: true,
			desc: "Device groups with their client strategy and device count."},
			func(in struct {
				paging
				Q    string `json:"q,omitempty" jsonschema:"search in the name"`
				Sort string `json:"sort,omitempty" jsonschema:"name, device_count or created_at; prefix - for descending"`
			}) (Request, error) {
				return get("/device-groups", in.paging.query().str("q", in.Q).str("sort", in.Sort))
			}),

		// Address books.
		def(toolSpec{name: "list_address_books", title: "List address books",
			desc: "Address books visible to the caller (personal and shared) with permission, entry and share counts."},
			func(in struct {
				paging
				Q           string `json:"q,omitempty" jsonschema:"search in the name"`
				Scope       string `json:"scope,omitempty" jsonschema:"accessible (default) or all (admins: every user's books)"`
				OwnerUserID *int64 `json:"owner_user_id,omitempty" jsonschema:"only books of this owner"`
				Kind        string `json:"kind,omitempty" jsonschema:"personal or shared"`
				Sort        string `json:"sort,omitempty" jsonschema:"name, entry_count or updated_at; prefix - for descending"`
			}) (Request, error) {
				return get("/address-books", in.paging.query().str("q", in.Q).str("scope", in.Scope).
					i64("owner_user_id", in.OwnerUserID).str("kind", in.Kind).str("sort", in.Sort))
			}),
		def(toolSpec{name: "get_address_book", title: "Address book detail",
			desc: "One address book."},
			func(in bookRef) (Request, error) { return get(fmt.Sprintf("/address-books/%d", in.BookID), nil) }),
		def(toolSpec{name: "list_address_book_entries", title: "Address book entries",
			desc: "Entries (peers) of an address book with alias, tags and note; passwords are never returned."},
			func(in struct {
				bookRef
				paging
				Q    string   `json:"q,omitempty" jsonschema:"search in RustDesk ID, alias, hostname"`
				Tags []string `json:"tags,omitempty" jsonschema:"only entries with these tags"`
				Sort string   `json:"sort,omitempty" jsonschema:"alias, rustdesk_id, hostname or updated_at; prefix - for descending"`
			}) (Request, error) {
				return get(fmt.Sprintf("/address-books/%d/entries", in.BookID),
					in.paging.query().str("q", in.Q).list("tag", in.Tags).str("sort", in.Sort))
			}),
		def(toolSpec{name: "list_address_book_shares", title: "Address book shares",
			desc: "Who a shared address book is shared with (users or user groups) and with which permission."},
			func(in bookRef) (Request, error) { return get(fmt.Sprintf("/address-books/%d/shares", in.BookID), nil) }),
		def(toolSpec{name: "list_address_book_tags", title: "Address book tags",
			desc: "Tags of an address book with their colors."},
			func(in bookRef) (Request, error) { return get(fmt.Sprintf("/address-books/%d/tags", in.BookID), nil) }),

		// Audit.
		def(toolSpec{name: "audit_connections", title: "Connection audit",
			desc: "Remote connections (who connected to which device, type, start/end, IP); users see connections to their own devices."},
			func(in struct {
				paging
				timeRange
				Q        string `json:"q,omitempty" jsonschema:"search in device, peer and user names"`
				DeviceID *int64 `json:"device_id,omitempty" jsonschema:"only this device"`
				ConnType *int64 `json:"conn_type,omitempty" jsonschema:"0 remote desktop, 1 file transfer, 2 port forward, 3 camera, 4 terminal"`
				Active   *bool  `json:"active,omitempty" jsonschema:"only connections still open (true) or closed (false)"`
				Sort     string `json:"sort,omitempty" jsonschema:"started_at or ended_at; prefix - for descending (default -started_at)"`
			}) (Request, error) {
				return get("/audit/connections", in.timeRange.apply(in.paging.query()).str("q", in.Q).
					i64("device_id", in.DeviceID).i64("conn_type", in.ConnType).boolean("active", in.Active).str("sort", in.Sort))
			}),
		def(toolSpec{name: "audit_files", title: "File-transfer audit",
			desc: "File transfers between devices (path, direction, size)."},
			func(in struct {
				paging
				timeRange
				Q         string `json:"q,omitempty" jsonschema:"search in paths and device names"`
				DeviceID  *int64 `json:"device_id,omitempty" jsonschema:"only this device"`
				Direction *int64 `json:"direction,omitempty" jsonschema:"0 remote to local (download), 1 local to remote (upload)"`
			}) (Request, error) {
				return get("/audit/files", in.timeRange.apply(in.paging.query()).str("q", in.Q).
					i64("device_id", in.DeviceID).i64("direction", in.Direction))
			}),
		def(toolSpec{name: "audit_logins", title: "Login audit",
			desc: "Panel and client login attempts with result, method and IP (admins see all, users their own)."},
			func(in struct {
				paging
				timeRange
				Q          string `json:"q,omitempty" jsonschema:"search in username and IP"`
				UserID     *int64 `json:"user_id,omitempty" jsonschema:"only this user"`
				Result     string `json:"result,omitempty" jsonschema:"success or failure"`
				Method     string `json:"method,omitempty" jsonschema:"password, oidc, webauth or passkey"`
				ClientKind string `json:"client_kind,omitempty" jsonschema:"web (panel) or client (RustDesk client)"`
			}) (Request, error) {
				return get("/audit/logins", in.timeRange.apply(in.paging.query()).str("q", in.Q).
					i64("user_id", in.UserID).str("result", in.Result).str("method", in.Method).str("client_kind", in.ClientKind))
			}),
		def(toolSpec{name: "audit_admin", title: "Admin audit", admin: true,
			desc: "Administrative actions in the panel (who changed what, when, from which IP; via_api_token marks API/MCP calls)."},
			func(in struct {
				paging
				timeRange
				Q           string `json:"q,omitempty" jsonschema:"free-text search"`
				ActorUserID *int64 `json:"actor_user_id,omitempty" jsonschema:"only actions by this user"`
				Action      string `json:"action,omitempty" jsonschema:"action name, e.g. user.update, device.delete"`
				TargetType  string `json:"target_type,omitempty" jsonschema:"target type, e.g. user, device, acl"`
			}) (Request, error) {
				return get("/audit/admin", in.timeRange.apply(in.paging.query()).str("q", in.Q).
					i64("actor_user_id", in.ActorUserID).str("action", in.Action).str("target_type", in.TargetType))
			}),
		def(toolSpec{name: "audit_alarms", title: "Client security alarms", admin: true,
			desc: "Security alarms reported by RustDesk clients (e.g. repeated wrong passwords)."},
			func(in struct {
				paging
				timeRange
				Q         string `json:"q,omitempty" jsonschema:"free-text search"`
				AlarmType *int64 `json:"alarm_type,omitempty" jsonschema:"numeric RustDesk alarm type"`
			}) (Request, error) {
				return get("/audit/alarms", in.timeRange.apply(in.paging.query()).str("q", in.Q).i64("alarm_type", in.AlarmType))
			}),

		// Access control.
		def(toolSpec{name: "list_acls", title: "List connection ACL rules", admin: true,
			desc: "Connection ACL rules (who may connect to which devices, with which control role), in priority order."},
			func(noArgs) (Request, error) { return get("/acls", nil) }),
		def(toolSpec{name: "get_acl", title: "ACL rule detail", admin: true, desc: "One connection ACL rule."},
			func(in idRef) (Request, error) { return get(fmt.Sprintf("/acls/%d", in.ID), nil) }),
		def(toolSpec{name: "get_acl_policy", title: "Access policy (HuJSON)", admin: true,
			desc: "The whole access policy (ACL rules, roles, test assertions) exported as HuJSON text."},
			func(noArgs) (Request, error) { return get("/acls/policy", nil) }),
		def(toolSpec{name: "test_acl", title: "Test access", admin: true, method: http.MethodPost,
			desc: "Dry run: would this user be allowed to connect to this device, and by which rule and control role. Changes nothing (needs a full-access token because it is a POST)."},
			func(in struct {
				UserID   int64 `json:"user_id" jsonschema:"user id"`
				DeviceID int64 `json:"device_id" jsonschema:"internal device id"`
			}) (Request, error) {
				return Request{Path: "/acls/test", Body: map[string]any{"user_id": in.UserID, "device_id": in.DeviceID}}, nil
			}),
		def(toolSpec{name: "test_acl_policy", title: "Validate access policy", admin: true, method: http.MethodPost,
			desc: "Dry run: validate a HuJSON access policy and evaluate its test assertions without applying it (needs a full-access token because it is a POST)."},
			func(in struct {
				Policy string `json:"policy" jsonschema:"the complete policy as HuJSON text"`
			}) (Request, error) {
				return Request{Path: "/acls/policy/test", Body: map[string]any{"policy": in.Policy}}, nil
			}),
		def(toolSpec{name: "list_control_roles", title: "List control roles", admin: true,
			desc: "Control roles: what a connecting user may do (keyboard/mouse, clipboard, files, audio, terminal, tunnels, restart)."},
			func(noArgs) (Request, error) { return get("/control-roles", nil) }),
		def(toolSpec{name: "list_strategies", title: "List client strategies", admin: true,
			desc: "Client MDM strategies: RustDesk client options pushed to devices by group."},
			func(noArgs) (Request, error) { return get("/strategies", nil) }),
		def(toolSpec{name: "get_strategy", title: "Client strategy detail", admin: true, desc: "One client strategy with its options."},
			func(in idRef) (Request, error) { return get(fmt.Sprintf("/strategies/%d", in.ID), nil) }),

		// Server (hbbs/hbbr).
		def(toolSpec{name: "get_server_settings", title: "hbbs/hbbr settings", admin: true,
			desc: "Desired hbbs/hbbr settings (relay servers, must_login, bandwidth limits, block lists), the values read back from the servers and their sync state."},
			func(noArgs) (Request, error) { return get("/server/settings", nil) }),
		def(toolSpec{name: "get_client_config", title: "Client connection settings", admin: true,
			desc: "ID server, relay server and public key that RustDesk clients need, and the encoded configuration string."},
			func(noArgs) (Request, error) { return get("/server/client-config", nil) }),
		def(toolSpec{name: "get_client_options", title: "Client options", admin: true,
			desc: "Options pushed to RustDesk clients in heartbeats (WebRTC ICE servers, congestion control)."},
			func(noArgs) (Request, error) { return get("/server/client-options", nil) }),
		def(toolSpec{name: "list_blocked_ips", title: "hbbs IP blocker", admin: true,
			desc: "IPs currently throttled by the hbbs ip-blocker."},
			func(in paging) (Request, error) { return get("/server/ip-blocker", in.query()) }),
		def(toolSpec{name: "list_ip_changes", title: "hbbs IP changes", admin: true,
			desc: "RustDesk IDs that registered from several IPs (possible ID theft or roaming)."},
			func(in paging) (Request, error) { return get("/server/ip-changes", in.query()) }),
		def(toolSpec{name: "list_punch_requests", title: "Punch requests", admin: true,
			desc: "Connection (punch-hole) requests seen by hbbs."},
			func(in struct {
				paging
				timeRange
				Q string `json:"q,omitempty" jsonschema:"search in IDs and IPs"`
			}) (Request, error) {
				return get("/server/punch-requests", in.timeRange.apply(in.paging.query()).str("q", in.Q))
			}),
		def(toolSpec{name: "relay_usage", title: "Active relayed sessions (local hbbr)", admin: true,
			desc: "Active relays from the local hbbr usage table."},
			func(noArgs) (Request, error) { return get("/server/relay-usage", nil) }),
		def(toolSpec{name: "server_logs", title: "Server logs", admin: true,
			desc: "Recent log lines of hbbs, hbbr and the panel from the in-memory buffer, newest last."},
			func(in struct {
				Source string `json:"source,omitempty" jsonschema:"comma-separated sources: hbbs, hbbr, panel, other (default all)"`
				Level  string `json:"level,omitempty" jsonschema:"minimum level: debug, info, warn, error"`
				Q      string `json:"q,omitempty" jsonschema:"substring filter"`
				Limit  int    `json:"limit,omitempty" jsonschema:"number of lines, 1-1000 (default 200)"`
				Before *int64 `json:"before,omitempty" jsonschema:"only lines with a sequence number below this (older page)"`
			}) (Request, error) {
				limit := in.Limit
				if limit <= 0 {
					limit = 200
				}
				if limit > 1000 {
					limit = 1000
				}
				return get("/server/logs", query{}.str("source", in.Source).str("level", in.Level).
					str("q", in.Q).num("limit", limit).i64("before", in.Before))
			}),
		def(toolSpec{name: "list_console_commands", title: "hbbs console commands", admin: true,
			desc: "The allow-listed raw hbbs/hbbr console commands that hbbs_console may run."},
			func(noArgs) (Request, error) { return get("/server/console/commands", nil) }),

		// Relays and federation.
		def(toolSpec{name: "list_relays", title: "List relays", admin: true,
			desc: "Relays (local hbbr, static, relay agents) with health, agent state and the relay list handed out by hbbs."},
			func(noArgs) (Request, error) { return get("/relays", nil) }),
		def(toolSpec{name: "get_relay", title: "Relay detail", admin: true, desc: "One relay."},
			func(in idRef) (Request, error) { return get(fmt.Sprintf("/relays/%d", in.ID), nil) }),
		def(toolSpec{name: "relay_sessions", title: "Live relayed sessions", admin: true,
			desc: "Live relayed sessions of every relay that can report them, with the devices last seen at each peer IP."},
			func(noArgs) (Request, error) { return get("/relays/sessions", nil) }),
		def(toolSpec{name: "relay_traffic", title: "Relay traffic history", admin: true,
			desc: "Hourly traffic and session history of one relay."},
			func(in struct {
				idRef
				Hours int `json:"hours,omitempty" jsonschema:"history window in hours (default server-side)"`
			}) (Request, error) {
				return get(fmt.Sprintf("/relays/%d/traffic", in.ID), query{}.num("hours", in.Hours))
			}),
		def(toolSpec{name: "list_federation_peers", title: "Federation peers", admin: true,
			desc: "Peer RD Panels this panel federates with (relay sharing) and their sync state."},
			func(noArgs) (Request, error) { return get("/federation/peers", nil) }),
		def(toolSpec{name: "list_share_links", title: "Server share links",
			desc: "Server share links (connection settings pages): status, uses, expiry (the link token is never returned)."},
			func(in struct {
				Scope string `json:"scope,omitempty" jsonschema:"mine (default) or all (admins)"`
			}) (Request, error) {
				return get("/share-links", query{}.str("scope", in.Scope))
			}),

		// Panel settings.
		def(toolSpec{name: "get_panel_settings", title: "Panel settings", admin: true,
			desc: "Panel settings: authentication policy, branding, retention, share links."},
			func(noArgs) (Request, error) { return get("/settings", nil) }),
		def(toolSpec{name: "get_email_settings", title: "E-mail settings", admin: true,
			desc: "Outgoing e-mail (SMTP) configuration; the password is never returned."},
			func(noArgs) (Request, error) { return get("/settings/email", nil) }),
		def(toolSpec{name: "get_ldap_settings", title: "LDAP settings", admin: true,
			desc: "LDAP / Active Directory configuration and sync state; the bind password is never returned."},
			func(noArgs) (Request, error) { return get("/settings/ldap", nil) }),
		def(toolSpec{name: "list_identity_providers", title: "Identity providers", admin: true,
			desc: "Configured OIDC identity providers (client secrets are never returned)."},
			func(noArgs) (Request, error) { return get("/identity-providers", nil) }),

		// Escape hatch.
		def(toolSpec{name: "api_get", title: "Admin API GET",
			desc: "Read-only GET of any admin API path not covered by another tool (see the panel's /api/v1/docs). " +
				"Path is relative to /api/v1/admin, e.g. /relays/3/usage. Endpoints with secrets, downloads and streams are refused; JSON only."},
			func(in struct {
				Path  string            `json:"path" jsonschema:"path relative to /api/v1/admin, starting with /"`
				Query map[string]string `json:"query,omitempty" jsonschema:"query parameters"`
			}) (Request, error) {
				p, err := checkAPIGetPath(in.Path)
				if err != nil {
					return Request{}, err
				}
				q := query{}
				for k, v := range in.Query {
					q.str(k, v)
				}
				return get(p, q)
			}),
	}
}
