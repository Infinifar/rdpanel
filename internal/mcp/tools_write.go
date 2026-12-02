package mcp

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// body collects the fields of a JSON request body; nil pointers are left
// out so PATCH requests change only what the agent passed.
type body map[string]any

func (b body) str(k string, v *string) body {
	if v != nil {
		b[k] = *v
	}
	return b
}

func (b body) text(k, v string) body {
	if v != "" {
		b[k] = v
	}
	return b
}

func (b body) i64(k string, v *int64) body {
	if v != nil {
		b[k] = *v
	}
	return b
}

// ref sets a nullable id: 0 clears it (JSON null).
func (b body) ref(k string, v *int64) body {
	if v != nil {
		if *v == 0 {
			b[k] = nil
		} else {
			b[k] = *v
		}
	}
	return b
}

func (b body) boolean(k string, v *bool) body {
	if v != nil {
		b[k] = *v
	}
	return b
}

func (b body) list(k string, v []string) body {
	if v != nil {
		b[k] = v
	}
	return b
}

var errNothingToChange = errors.New("nothing to change: pass at least one field")

// patch returns a PATCH request, refusing an empty body.
func patch(path string, b body) (Request, error) {
	if len(b) == 0 {
		return Request{}, errNothingToChange
	}
	return Request{Method: http.MethodPatch, Path: path, Body: b}, nil
}

func post(path string, b any) (Request, error) {
	return Request{Method: http.MethodPost, Path: path, Body: b}, nil
}

// Shared field sets.

type userGroupFields struct {
	Name          *string `json:"name,omitempty" jsonschema:"group name"`
	Note          *string `json:"note,omitempty" jsonschema:"free-text note"`
	Visibility    *string `json:"visibility,omitempty" jsonschema:"self (members see only themselves in pickers) or shared (members see each other)"`
	CanShareLinks *bool   `json:"can_share_links,omitempty" jsonschema:"members may create server share links"`
}

func (f userGroupFields) body() body {
	return body{}.str("name", f.Name).str("note", f.Note).str("visibility", f.Visibility).boolean("can_share_links", f.CanShareLinks)
}

type deviceGroupFields struct {
	Name       *string `json:"name,omitempty" jsonschema:"group name"`
	Note       *string `json:"note,omitempty" jsonschema:"free-text note"`
	StrategyID *int64  `json:"strategy_id,omitempty" jsonschema:"client strategy for the group's devices; 0 clears"`
}

func (f deviceGroupFields) body() body {
	return body{}.str("name", f.Name).str("note", f.Note).ref("strategy_id", f.StrategyID)
}

type entryFields struct {
	Alias      *string  `json:"alias,omitempty" jsonschema:"display name in the address book"`
	Hostname   *string  `json:"hostname,omitempty" jsonschema:"host name"`
	OSUsername *string  `json:"os_username,omitempty" jsonschema:"OS user name"`
	Platform   *string  `json:"platform,omitempty" jsonschema:"Windows, Linux, Mac OS, Android..."`
	Note       *string  `json:"note,omitempty" jsonschema:"free-text note"`
	Tags       []string `json:"tags,omitempty" jsonschema:"tag names (unknown tags are created); replaces the entry's tags"`
}

func (f entryFields) body() body {
	return body{}.str("alias", f.Alias).str("hostname", f.Hostname).str("os_username", f.OSUsername).
		str("platform", f.Platform).str("note", f.Note).list("tags", f.Tags)
}

type aclFields struct {
	Name          *string `json:"name,omitempty" jsonschema:"rule name"`
	Action        *string `json:"action,omitempty" jsonschema:"allow or deny"`
	Priority      *int64  `json:"priority,omitempty" jsonschema:"evaluation order, lower first"`
	Enabled       *bool   `json:"enabled,omitempty" jsonschema:"rule is active"`
	Note          *string `json:"note,omitempty" jsonschema:"free-text note"`
	UserID        *int64  `json:"user_id,omitempty" jsonschema:"subject: this user (0 clears)"`
	UserGroupID   *int64  `json:"user_group_id,omitempty" jsonschema:"subject: this user group (0 clears)"`
	DeviceID      *int64  `json:"device_id,omitempty" jsonschema:"target: this device (0 clears)"`
	DeviceGroupID *int64  `json:"device_group_id,omitempty" jsonschema:"target: this device group (0 clears)"`
	ControlRoleID *int64  `json:"control_role_id,omitempty" jsonschema:"control role granted by an allow rule (0 = default role)"`
}

func (f aclFields) body() body {
	return body{}.str("name", f.Name).str("action", f.Action).i64("priority", f.Priority).boolean("enabled", f.Enabled).
		str("note", f.Note).ref("user_id", f.UserID).ref("user_group_id", f.UserGroupID).ref("device_id", f.DeviceID).
		ref("device_group_id", f.DeviceGroupID).ref("control_role_id", f.ControlRoleID)
}

type controlRoleFields struct {
	Name               *string `json:"name,omitempty" jsonschema:"role name"`
	Note               *string `json:"note,omitempty" jsonschema:"free-text note"`
	AllowKeyboardMouse *bool   `json:"allow_keyboard_mouse,omitempty" jsonschema:"control keyboard and mouse"`
	AllowClipboard     *bool   `json:"allow_clipboard,omitempty" jsonschema:"use the clipboard"`
	AllowFileTransfer  *bool   `json:"allow_file_transfer,omitempty" jsonschema:"transfer files"`
	AllowAudio         *bool   `json:"allow_audio,omitempty" jsonschema:"hear audio"`
	AllowTerminal      *bool   `json:"allow_terminal,omitempty" jsonschema:"open a terminal"`
	AllowTCPTunneling  *bool   `json:"allow_tcp_tunneling,omitempty" jsonschema:"TCP tunnels / port forwarding"`
	AllowRestart       *bool   `json:"allow_restart,omitempty" jsonschema:"restart the remote device"`
}

func (f controlRoleFields) body() body {
	return body{}.str("name", f.Name).str("note", f.Note).boolean("allow_keyboard_mouse", f.AllowKeyboardMouse).
		boolean("allow_clipboard", f.AllowClipboard).boolean("allow_file_transfer", f.AllowFileTransfer).
		boolean("allow_audio", f.AllowAudio).boolean("allow_terminal", f.AllowTerminal).
		boolean("allow_tcp_tunneling", f.AllowTCPTunneling).boolean("allow_restart", f.AllowRestart)
}

type strategyFields struct {
	Name          *string        `json:"name,omitempty" jsonschema:"strategy name"`
	Note          *string        `json:"note,omitempty" jsonschema:"free-text note"`
	ConfigOptions map[string]any `json:"config_options,omitempty" jsonschema:"RustDesk client options (key: value) pushed to the devices"`
}

func (f strategyFields) body() body {
	b := body{}.str("name", f.Name).str("note", f.Note)
	if f.ConfigOptions != nil {
		b["config_options"] = f.ConfigOptions
	}
	return b
}

func requireName(n *string) error {
	if n == nil || strings.TrimSpace(*n) == "" {
		return errors.New("name is required")
	}
	return nil
}

func writeTools() []toolEntry {
	return []toolEntry{
		// Devices.
		def(toolSpec{name: "update_device", title: "Update device", tier: TierWrite, method: http.MethodPatch, idempotent: true,
			desc: "Change a device's alias, note, owner, device group or client strategy (users may change only alias/note of their own devices)."},
			func(in struct {
				deviceRef
				Alias         *string `json:"alias,omitempty" jsonschema:"display name"`
				Note          *string `json:"note,omitempty" jsonschema:"free-text note"`
				OwnerUserID   *int64  `json:"owner_user_id,omitempty" jsonschema:"owner user id; 0 clears"`
				DeviceGroupID *int64  `json:"device_group_id,omitempty" jsonschema:"device group id; 0 clears"`
				StrategyID    *int64  `json:"strategy_id,omitempty" jsonschema:"client strategy id; 0 clears"`
			}) (Request, error) {
				return patch(fmt.Sprintf("/devices/%d", in.DeviceID), body{}.str("alias", in.Alias).str("note", in.Note).
					ref("owner_user_id", in.OwnerUserID).ref("device_group_id", in.DeviceGroupID).ref("strategy_id", in.StrategyID))
			}),

		// Users. Passwords never pass through MCP; role, status and the
		// 2FA requirement are changed by set_user_access (dangerous).
		def(toolSpec{name: "create_user", title: "Create user", tier: TierWrite, method: http.MethodPost, admin: true,
			desc: "Create a panel user with the user role and no password: they sign in via OIDC/LDAP, a password reset e-mail, " +
				"or an admin sets a password in the panel or with `rdpanel user reset-password`. Promote with set_user_access."},
			func(in struct {
				Username    string  `json:"username" jsonschema:"login name"`
				DisplayName string  `json:"display_name,omitempty" jsonschema:"full name"`
				Email       string  `json:"email,omitempty" jsonschema:"e-mail address"`
				Note        string  `json:"note,omitempty" jsonschema:"free-text note"`
				UserGroupID *int64  `json:"user_group_id,omitempty" jsonschema:"user group id"`
				Status      *string `json:"status,omitempty" jsonschema:"active (default) or disabled"`
			}) (Request, error) {
				if strings.TrimSpace(in.Username) == "" {
					return Request{}, errors.New("username is required")
				}
				return post("/users", body{"username": in.Username, "role": "user"}.text("display_name", in.DisplayName).
					text("email", in.Email).text("note", in.Note).ref("user_group_id", in.UserGroupID).str("status", in.Status))
			}),
		def(toolSpec{name: "update_user", title: "Update user profile", tier: TierWrite, method: http.MethodPatch, admin: true, idempotent: true,
			desc: "Change a user's username, display name, e-mail, note or user group (not role, status or 2FA: see set_user_access)."},
			func(in struct {
				userRef
				Username    *string `json:"username,omitempty" jsonschema:"login name"`
				DisplayName *string `json:"display_name,omitempty" jsonschema:"full name"`
				Email       *string `json:"email,omitempty" jsonschema:"e-mail address; empty string clears"`
				Note        *string `json:"note,omitempty" jsonschema:"free-text note"`
				UserGroupID *int64  `json:"user_group_id,omitempty" jsonschema:"user group id; 0 clears"`
			}) (Request, error) {
				b := body{}.str("username", in.Username).str("display_name", in.DisplayName).str("note", in.Note).
					ref("user_group_id", in.UserGroupID)
				if in.Email != nil {
					if *in.Email == "" {
						b["email"] = nil
					} else {
						b["email"] = *in.Email
					}
				}
				return patch(fmt.Sprintf("/users/%d", in.UserID), b)
			}),

		// Groups.
		def(toolSpec{name: "create_user_group", title: "Create user group", tier: TierWrite, method: http.MethodPost, admin: true,
			desc: "Create a user group."},
			func(in userGroupFields) (Request, error) {
				if err := requireName(in.Name); err != nil {
					return Request{}, err
				}
				return post("/user-groups", in.body())
			}),
		def(toolSpec{name: "update_user_group", title: "Update user group", tier: TierWrite, method: http.MethodPatch, admin: true, idempotent: true,
			desc: "Change a user group."},
			func(in struct {
				GroupID int64 `json:"group_id" jsonschema:"user group id"`
				userGroupFields
			}) (Request, error) {
				return patch(fmt.Sprintf("/user-groups/%d", in.GroupID), in.userGroupFields.body())
			}),
		def(toolSpec{name: "create_device_group", title: "Create device group", tier: TierWrite, method: http.MethodPost, admin: true,
			desc: "Create a device group."},
			func(in deviceGroupFields) (Request, error) {
				if err := requireName(in.Name); err != nil {
					return Request{}, err
				}
				return post("/device-groups", in.body())
			}),
		def(toolSpec{name: "update_device_group", title: "Update device group", tier: TierWrite, method: http.MethodPatch, admin: true, idempotent: true,
			desc: "Change a device group."},
			func(in struct {
				GroupID int64 `json:"group_id" jsonschema:"device group id"`
				deviceGroupFields
			}) (Request, error) {
				return patch(fmt.Sprintf("/device-groups/%d", in.GroupID), in.deviceGroupFields.body())
			}),

		// Address books (default/entry passwords are not settable here).
		def(toolSpec{name: "create_address_book", title: "Create shared address book", tier: TierWrite, method: http.MethodPost,
			desc: "Create a shared address book owned by the caller (admins may name another owner)."},
			func(in struct {
				Name        string `json:"name" jsonschema:"book name"`
				Note        string `json:"note,omitempty" jsonschema:"free-text note"`
				OwnerUserID *int64 `json:"owner_user_id,omitempty" jsonschema:"owner (admins only)"`
			}) (Request, error) {
				if strings.TrimSpace(in.Name) == "" {
					return Request{}, errors.New("name is required")
				}
				return post("/address-books", body{"name": in.Name}.text("note", in.Note).i64("owner_user_id", in.OwnerUserID))
			}),
		def(toolSpec{name: "update_address_book", title: "Rename address book", tier: TierWrite, method: http.MethodPatch, idempotent: true,
			desc: "Rename an address book or change its note (needs full permission on the book)."},
			func(in struct {
				bookRef
				Name *string `json:"name,omitempty" jsonschema:"book name"`
				Note *string `json:"note,omitempty" jsonschema:"free-text note"`
			}) (Request, error) {
				return patch(fmt.Sprintf("/address-books/%d", in.BookID), body{}.str("name", in.Name).str("note", in.Note))
			}),
		def(toolSpec{name: "add_address_book_entry", title: "Add address book entry", tier: TierWrite, method: http.MethodPost,
			desc: "Add a peer (RustDesk ID) to an address book (needs read_write permission)."},
			func(in struct {
				bookRef
				RustdeskID string `json:"rustdesk_id" jsonschema:"RustDesk ID of the peer"`
				entryFields
			}) (Request, error) {
				if strings.TrimSpace(in.RustdeskID) == "" {
					return Request{}, errors.New("rustdesk_id is required")
				}
				b := in.entryFields.body()
				b["rustdesk_id"] = strings.TrimSpace(in.RustdeskID)
				return post(fmt.Sprintf("/address-books/%d/entries", in.BookID), b)
			}),
		def(toolSpec{name: "update_address_book_entry", title: "Update address book entry", tier: TierWrite, method: http.MethodPatch, idempotent: true,
			desc: "Change an address book entry's alias, note, tags or details (needs read_write permission)."},
			func(in struct {
				bookRef
				EntryID int64 `json:"entry_id" jsonschema:"entry id (from list_address_book_entries)"`
				entryFields
			}) (Request, error) {
				return patch(fmt.Sprintf("/address-books/%d/entries/%d", in.BookID, in.EntryID), in.entryFields.body())
			}),
		def(toolSpec{name: "add_devices_to_address_book", title: "Add devices to address book", tier: TierWrite, method: http.MethodPost, idempotent: true,
			desc: "Add registered devices as address book entries; devices already in the book are skipped."},
			func(in struct {
				bookRef
				DeviceIDs []int64  `json:"device_ids" jsonschema:"internal device ids"`
				Tags      []string `json:"tags,omitempty" jsonschema:"tags for the new entries"`
			}) (Request, error) {
				if len(in.DeviceIDs) == 0 {
					return Request{}, errors.New("device_ids is required")
				}
				return post(fmt.Sprintf("/address-books/%d/entries/from-devices", in.BookID),
					body{"device_ids": in.DeviceIDs}.list("tags", in.Tags))
			}),
		def(toolSpec{name: "tag_address_book_entries", title: "Tag address book entries", tier: TierWrite, method: http.MethodPost, idempotent: true,
			desc: "Add, remove or replace tags on several address book entries."},
			func(in struct {
				bookRef
				EntryIDs []int64  `json:"entry_ids" jsonschema:"entry ids"`
				Action   string   `json:"action" jsonschema:"add_tags, remove_tags or set_tags"`
				Tags     []string `json:"tags" jsonschema:"tag names"`
			}) (Request, error) {
				switch in.Action {
				case "add_tags", "remove_tags", "set_tags":
				default:
					return Request{}, errors.New("action must be add_tags, remove_tags or set_tags (deleting entries is delete_address_book_entry)")
				}
				if len(in.EntryIDs) == 0 {
					return Request{}, errors.New("entry_ids is required")
				}
				return post(fmt.Sprintf("/address-books/%d/entries/bulk", in.BookID),
					body{"action": in.Action, "entry_ids": in.EntryIDs, "tags": nonNil(in.Tags)})
			}),
		def(toolSpec{name: "create_address_book_tag", title: "Create address book tag", tier: TierWrite, method: http.MethodPost,
			desc: "Create a tag in an address book."},
			func(in struct {
				bookRef
				Name      string `json:"name" jsonschema:"tag name"`
				ColorARGB *int64 `json:"color_argb,omitempty" jsonschema:"ARGB color as an integer, e.g. 4288585374 (0xFF9E9E9E, the default grey)"`
			}) (Request, error) {
				color := int64(0xFF9E9E9E)
				if in.ColorARGB != nil {
					color = *in.ColorARGB
				}
				return post(fmt.Sprintf("/address-books/%d/tags", in.BookID), body{"name": in.Name, "color_argb": color})
			}),
		def(toolSpec{name: "share_address_book", title: "Share address book", tier: TierWrite, method: http.MethodPost,
			desc: "Share an address book with a user or a user group (needs full permission on the book)."},
			func(in struct {
				bookRef
				GranteeType string `json:"grantee_type" jsonschema:"user or group"`
				GranteeID   int64  `json:"grantee_id" jsonschema:"user id or user group id"`
				Permission  string `json:"permission" jsonschema:"read, read_write or full"`
			}) (Request, error) {
				return post(fmt.Sprintf("/address-books/%d/shares", in.BookID),
					body{"grantee_type": in.GranteeType, "grantee_id": in.GranteeID, "permission": in.Permission})
			}),
		def(toolSpec{name: "update_address_book_share", title: "Change share permission", tier: TierWrite, method: http.MethodPatch, idempotent: true,
			desc: "Change the permission of an address book share."},
			func(in struct {
				bookRef
				ShareID    int64  `json:"share_id" jsonschema:"share id (from list_address_book_shares)"`
				Permission string `json:"permission" jsonschema:"read, read_write or full"`
			}) (Request, error) {
				return patch(fmt.Sprintf("/address-books/%d/shares/%d", in.BookID, in.ShareID), body{"permission": in.Permission})
			}),

		// Access control.
		def(toolSpec{name: "create_acl", title: "Create ACL rule", tier: TierWrite, method: http.MethodPost, admin: true,
			desc: "Create a connection ACL rule. Check the effect with test_acl afterwards."},
			func(in aclFields) (Request, error) {
				if err := requireName(in.Name); err != nil {
					return Request{}, err
				}
				if in.Action == nil {
					return Request{}, errors.New("action (allow or deny) is required")
				}
				return post("/acls", in.body())
			}),
		def(toolSpec{name: "update_acl", title: "Update ACL rule", tier: TierWrite, method: http.MethodPatch, admin: true, idempotent: true,
			desc: "Change a connection ACL rule (also to enable or disable it)."},
			func(in struct {
				idRef
				aclFields
			}) (Request, error) {
				return patch(fmt.Sprintf("/acls/%d", in.ID), in.aclFields.body())
			}),
		def(toolSpec{name: "create_control_role", title: "Create control role", tier: TierWrite, method: http.MethodPost, admin: true,
			desc: "Create a control role (what a connecting user may do)."},
			func(in controlRoleFields) (Request, error) {
				if err := requireName(in.Name); err != nil {
					return Request{}, err
				}
				return post("/control-roles", in.body())
			}),
		def(toolSpec{name: "update_control_role", title: "Update control role", tier: TierWrite, method: http.MethodPatch, admin: true, idempotent: true,
			desc: "Change a control role."},
			func(in struct {
				idRef
				controlRoleFields
			}) (Request, error) {
				return patch(fmt.Sprintf("/control-roles/%d", in.ID), in.controlRoleFields.body())
			}),
		def(toolSpec{name: "create_strategy", title: "Create client strategy", tier: TierWrite, method: http.MethodPost, admin: true,
			desc: "Create a client MDM strategy (RustDesk client options for devices of the groups that use it)."},
			func(in strategyFields) (Request, error) {
				if err := requireName(in.Name); err != nil {
					return Request{}, err
				}
				b := in.body()
				if _, ok := b["config_options"]; !ok {
					b["config_options"] = map[string]any{}
				}
				return post("/strategies", b)
			}),
		def(toolSpec{name: "update_strategy", title: "Update client strategy", tier: TierWrite, method: http.MethodPatch, admin: true, idempotent: true,
			desc: "Change a client MDM strategy; config_options replaces the whole option set."},
			func(in struct {
				idRef
				strategyFields
			}) (Request, error) {
				return patch(fmt.Sprintf("/strategies/%d", in.ID), in.strategyFields.body())
			}),

		// Operations.
		def(toolSpec{name: "ldap_sync", title: "Sync LDAP now", tier: TierWrite, method: http.MethodPost, admin: true, idempotent: true,
			desc: "Start an immediate background synchronization of users and groups from LDAP / Active Directory."},
			func(noArgs) (Request, error) { return post("/settings/ldap/sync", nil) }),
		def(toolSpec{name: "reapply_server_settings", title: "Re-apply hbbs/hbbr settings", tier: TierWrite, method: http.MethodPost, admin: true, idempotent: true,
			desc: "Make the reconciler push every desired hbbs/hbbr setting again now (no change to the settings themselves)."},
			func(noArgs) (Request, error) { return post("/server/settings/reapply", nil) }),
	}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
