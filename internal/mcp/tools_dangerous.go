package mcp

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// confirmArg is the confirmation every dangerous tool takes.
type confirmArg struct {
	Confirm string `json:"confirm" jsonschema:"must repeat the target exactly (see the description); ask the user before calling"`
}

func del(path string) (Request, error) {
	return Request{Method: http.MethodDelete, Path: path}, nil
}

// deleteTool declares a DELETE /<collection>/{id} tool confirmed by the id.
func deleteTool(name, title, desc, pathFmt string, admin bool) toolEntry {
	return def(toolSpec{name: name, title: title, tier: TierDangerous, method: http.MethodDelete, admin: admin, confirm: "id", desc: desc},
		func(in struct {
			ID int64 `json:"id" jsonschema:"id of the object to delete"`
			confirmArg
		}) (Request, error) {
			if err := confirmed(in.Confirm, "id", in.ID); err != nil {
				return Request{}, err
			}
			return del(fmt.Sprintf(pathFmt, in.ID))
		})
}

func dangerousTools() []toolEntry {
	return []toolEntry{
		// Devices.
		def(toolSpec{name: "delete_device", title: "Delete device", tier: TierDangerous, method: http.MethodDelete, admin: true, confirm: "device_id",
			desc: "Delete a device from the panel and revoke the client tokens bound to it. The device re-registers if its client is still running."},
			func(in struct {
				deviceRef
				confirmArg
			}) (Request, error) {
				if err := confirmed(in.Confirm, "device_id", in.DeviceID); err != nil {
					return Request{}, err
				}
				return del(fmt.Sprintf("/devices/%d", in.DeviceID))
			}),
		def(toolSpec{name: "kick_device", title: "Disconnect device sessions", tier: TierDangerous, method: http.MethodPost, admin: true, confirm: "device_id",
			desc: "Ask the device's client to drop its active remote sessions on its next heartbeat."},
			func(in struct {
				deviceRef
				confirmArg
			}) (Request, error) {
				if err := confirmed(in.Confirm, "device_id", in.DeviceID); err != nil {
					return Request{}, err
				}
				return post(fmt.Sprintf("/devices/%d/kick", in.DeviceID), nil)
			}),
		def(toolSpec{name: "bulk_devices", title: "Bulk device action", tier: TierDangerous, method: http.MethodPost, admin: true, confirm: "action",
			desc: "Apply one action to many devices: assign_owner, assign_group, assign_strategy, kick or delete."},
			func(in struct {
				DeviceIDs     []int64 `json:"device_ids" jsonschema:"internal device ids"`
				Action        string  `json:"action" jsonschema:"assign_owner, assign_group, assign_strategy, kick or delete"`
				OwnerUserID   *int64  `json:"owner_user_id,omitempty" jsonschema:"for assign_owner; 0 clears"`
				DeviceGroupID *int64  `json:"device_group_id,omitempty" jsonschema:"for assign_group; 0 clears"`
				StrategyID    *int64  `json:"strategy_id,omitempty" jsonschema:"for assign_strategy; 0 clears"`
				confirmArg
			}) (Request, error) {
				if err := confirmed(in.Confirm, "action", in.Action); err != nil {
					return Request{}, err
				}
				if len(in.DeviceIDs) == 0 {
					return Request{}, errors.New("device_ids is required")
				}
				b := body{"action": in.Action, "device_ids": in.DeviceIDs}
				switch in.Action {
				case "assign_owner":
					b["owner_user_id"] = nil
					b.ref("owner_user_id", in.OwnerUserID)
				case "assign_group":
					b["device_group_id"] = nil
					b.ref("device_group_id", in.DeviceGroupID)
				case "assign_strategy":
					b["strategy_id"] = nil
					b.ref("strategy_id", in.StrategyID)
				case "kick", "delete":
				default:
					return Request{}, fmt.Errorf("unknown action %q", in.Action)
				}
				return post("/devices/bulk", b)
			}),

		// Users.
		deleteTool("delete_user", "Delete user",
			"Delete a panel user, their sessions, tokens and personal address book (the last active admin and yourself cannot be deleted).",
			"/users/%d", true),
		def(toolSpec{name: "set_user_access", title: "Change role, status or 2FA requirement", tier: TierDangerous, method: http.MethodPatch, admin: true, idempotent: true, confirm: "user_id",
			desc: "Change a user's role (admin/user), status (active/disabled) or whether 2FA is required."},
			func(in struct {
				userRef
				Role         *string `json:"role,omitempty" jsonschema:"admin or user"`
				Status       *string `json:"status,omitempty" jsonschema:"active or disabled"`
				TOTPRequired *bool   `json:"totp_required,omitempty" jsonschema:"require two-factor authentication"`
				confirmArg
			}) (Request, error) {
				if err := confirmed(in.Confirm, "user_id", in.UserID); err != nil {
					return Request{}, err
				}
				return patch(fmt.Sprintf("/users/%d", in.UserID), body{}.str("role", in.Role).str("status", in.Status).
					boolean("totp_required", in.TOTPRequired))
			}),
		def(toolSpec{name: "reset_user_totp", title: "Reset user 2FA", tier: TierDangerous, method: http.MethodPost, admin: true, confirm: "user_id",
			desc: "Remove a user's TOTP secret and recovery codes (disables their authenticator 2FA; they must re-enrol if 2FA is required)."},
			func(in struct {
				userRef
				confirmArg
			}) (Request, error) {
				if err := confirmed(in.Confirm, "user_id", in.UserID); err != nil {
					return Request{}, err
				}
				return post(fmt.Sprintf("/users/%d/totp/reset", in.UserID), nil)
			}),
		def(toolSpec{name: "revoke_user_sessions", title: "Sign user out everywhere", tier: TierDangerous, method: http.MethodPost, admin: true, confirm: "user_id",
			desc: "Revoke all panel sessions and/or RustDesk client tokens of a user."},
			func(in struct {
				userRef
				Kind string `json:"kind,omitempty" jsonschema:"all (default), web (panel sessions) or client (RustDesk client tokens)"`
				confirmArg
			}) (Request, error) {
				if err := confirmed(in.Confirm, "user_id", in.UserID); err != nil {
					return Request{}, err
				}
				kind := in.Kind
				if kind == "" {
					kind = "all"
				}
				return post(fmt.Sprintf("/users/%d/sessions/revoke", in.UserID), body{"kind": kind})
			}),
		def(toolSpec{name: "revoke_user_session", title: "Revoke one session", tier: TierDangerous, method: http.MethodDelete, admin: true, confirm: "session_id",
			desc: "Revoke one panel session or client token of a user (ids from list_user_sessions)."},
			func(in struct {
				userRef
				SessionID int64 `json:"session_id" jsonschema:"session id"`
				confirmArg
			}) (Request, error) {
				if err := confirmed(in.Confirm, "session_id", in.SessionID); err != nil {
					return Request{}, err
				}
				return del(fmt.Sprintf("/users/%d/sessions/%d", in.UserID, in.SessionID))
			}),

		// Groups, books, access control.
		deleteTool("delete_user_group", "Delete user group", "Delete a user group; its members fall back to no group.",
			"/user-groups/%d", true),
		deleteTool("delete_device_group", "Delete device group", "Delete a device group; its devices fall back to no group.",
			"/device-groups/%d", true),
		deleteTool("delete_address_book", "Delete address book",
			"Delete a shared address book with all entries (owner or admin; personal books cannot be deleted).",
			"/address-books/%d", false),
		def(toolSpec{name: "delete_address_book_entry", title: "Delete address book entry", tier: TierDangerous, method: http.MethodDelete, confirm: "entry_id",
			desc: "Remove an entry from an address book."},
			func(in struct {
				bookRef
				EntryID int64 `json:"entry_id" jsonschema:"entry id"`
				confirmArg
			}) (Request, error) {
				if err := confirmed(in.Confirm, "entry_id", in.EntryID); err != nil {
					return Request{}, err
				}
				return del(fmt.Sprintf("/address-books/%d/entries/%d", in.BookID, in.EntryID))
			}),
		def(toolSpec{name: "unshare_address_book", title: "Remove address book share", tier: TierDangerous, method: http.MethodDelete, confirm: "share_id",
			desc: "Stop sharing an address book with a user or group."},
			func(in struct {
				bookRef
				ShareID int64 `json:"share_id" jsonschema:"share id"`
				confirmArg
			}) (Request, error) {
				if err := confirmed(in.Confirm, "share_id", in.ShareID); err != nil {
					return Request{}, err
				}
				return del(fmt.Sprintf("/address-books/%d/shares/%d", in.BookID, in.ShareID))
			}),
		def(toolSpec{name: "delete_address_book_tag", title: "Delete address book tag", tier: TierDangerous, method: http.MethodDelete, confirm: "tag_id",
			desc: "Delete a tag (it is removed from all entries)."},
			func(in struct {
				bookRef
				TagID int64 `json:"tag_id" jsonschema:"tag id"`
				confirmArg
			}) (Request, error) {
				if err := confirmed(in.Confirm, "tag_id", in.TagID); err != nil {
					return Request{}, err
				}
				return del(fmt.Sprintf("/address-books/%d/tags/%d", in.BookID, in.TagID))
			}),
		deleteTool("delete_acl", "Delete ACL rule", "Delete a connection ACL rule.", "/acls/%d", true),
		deleteTool("delete_control_role", "Delete control role", "Delete a control role.", "/control-roles/%d", true),
		deleteTool("delete_strategy", "Delete client strategy", "Delete a client MDM strategy.", "/strategies/%d", true),
		def(toolSpec{name: "apply_acl_policy", title: "Apply access policy", tier: TierDangerous, method: http.MethodPut, admin: true, confirm: `word "apply"`,
			desc: "Replace the whole access policy (ACL rules, roles, assertions) with a HuJSON document; the panel validates it and runs its tests first. Run test_acl_policy before."},
			func(in struct {
				Policy string `json:"policy" jsonschema:"the complete policy as HuJSON text"`
				confirmArg
			}) (Request, error) {
				if err := confirmed(in.Confirm, "the word", "apply"); err != nil {
					return Request{}, err
				}
				return Request{Method: http.MethodPut, Path: "/acls/policy", Body: body{"policy": in.Policy}}, nil
			}),

		// Server-wide settings.
		def(toolSpec{name: "update_server_settings", title: "Change hbbs/hbbr settings", tier: TierDangerous, method: http.MethodPatch, admin: true, idempotent: true, confirm: `word "apply"`,
			desc: "Partially change the desired hbbs/hbbr settings; the reconciler applies them to the running servers at once. " +
				"Keys: must_login, always_use_relay, relay_servers, blacklist, blocklist, limit_speed_mbps, single_bandwidth_mbps, " +
				"total_bandwidth_mbps, downgrade_threshold, downgrade_start_check_s, tcp_keepalive, webrtc."},
			func(in struct {
				Settings map[string]any `json:"settings" jsonschema:"the keys to change and their new values"`
				confirmArg
			}) (Request, error) {
				if err := confirmed(in.Confirm, "the word", "apply"); err != nil {
					return Request{}, err
				}
				return patch("/server/settings", body(in.Settings))
			}),
		def(toolSpec{name: "update_panel_settings", title: "Change panel settings", tier: TierDangerous, method: http.MethodPatch, admin: true, idempotent: true, confirm: `word "apply"`,
			desc: "Partially change panel settings by section (auth policy, branding, retention, share_links); see get_panel_settings for the keys."},
			func(in struct {
				Auth       map[string]any `json:"auth,omitempty" jsonschema:"authentication policy keys"`
				Branding   map[string]any `json:"branding,omitempty" jsonschema:"title, welcome_markdown, web_client_url"`
				Retention  map[string]any `json:"retention,omitempty" jsonschema:"retention periods"`
				ShareLinks map[string]any `json:"share_links,omitempty" jsonschema:"enabled, page_title, description"`
				confirmArg
			}) (Request, error) {
				if err := confirmed(in.Confirm, "the word", "apply"); err != nil {
					return Request{}, err
				}
				b := body{}
				for k, v := range map[string]map[string]any{"auth": in.Auth, "branding": in.Branding, "retention": in.Retention, "share_links": in.ShareLinks} {
					if v != nil {
						b[k] = v
					}
				}
				return patch("/settings", b)
			}),
		def(toolSpec{name: "unblock_ip", title: "Unblock IP in hbbs", tier: TierDangerous, method: http.MethodDelete, admin: true, confirm: "ip",
			desc: "Remove an IP from the hbbs ip-blocker."},
			func(in struct {
				IP string `json:"ip" jsonschema:"the blocked IP address"`
				confirmArg
			}) (Request, error) {
				ip := strings.TrimSpace(in.IP)
				if err := confirmed(in.Confirm, "ip", ip); err != nil {
					return Request{}, err
				}
				if ip == "" {
					return Request{}, errors.New("ip is required")
				}
				return del("/server/ip-blocker/" + url.PathEscape(ip))
			}),
		def(toolSpec{name: "forget_ip_changes", title: "Forget ID's IP history", tier: TierDangerous, method: http.MethodDelete, admin: true, confirm: "rustdesk_id",
			desc: "Forget the IP history hbbs keeps for one RustDesk ID."},
			func(in struct {
				RustdeskID string `json:"rustdesk_id" jsonschema:"RustDesk ID"`
				confirmArg
			}) (Request, error) {
				id := strings.TrimSpace(in.RustdeskID)
				if err := confirmed(in.Confirm, "rustdesk_id", id); err != nil {
					return Request{}, err
				}
				if id == "" {
					return Request{}, errors.New("rustdesk_id is required")
				}
				return del("/server/ip-changes/" + url.PathEscape(id))
			}),
		def(toolSpec{name: "hbbs_console", title: "Run hbbs/hbbr console command", tier: TierDangerous, method: http.MethodPost, admin: true, confirm: "cmd",
			desc: "Run one allow-listed raw console command against hbbs or hbbr (list them with list_console_commands); audited by the panel."},
			func(in struct {
				Target string   `json:"target" jsonschema:"hbbs or hbbr"`
				Cmd    string   `json:"cmd" jsonschema:"full command name"`
				Args   []string `json:"args,omitempty" jsonschema:"arguments (no spaces inside one argument)"`
				confirmArg
			}) (Request, error) {
				if err := confirmed(in.Confirm, "cmd", in.Cmd); err != nil {
					return Request{}, err
				}
				return post("/server/console", body{"target": in.Target, "cmd": in.Cmd}.list("args", in.Args))
			}),
	}
}

// catalog is every tool, in the order tools/list shows them.
func catalog() []toolEntry {
	var all []toolEntry
	all = append(all, readTools()...)
	all = append(all, writeTools()...)
	all = append(all, dangerousTools()...)
	return all
}
