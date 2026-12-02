package mcp

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
)

// Redacted replaces secret values in tool output.
const Redacted = "[redacted]"

// secretKeys are JSON keys whose string/array/object values never reach the
// MCP client. The admin API already keeps secrets write-only; this is a
// second line of defence for endpoints reached through api_get and for
// future fields.
var secretKeys = map[string]bool{
	"password": true, "passwd": true, "secret": true, "token": true, "csrf_token": true,
	"auth_token": true, "api_token": true, "access_token": true, "refresh_token": true,
	"id_token": true, "client_secret": true, "bind_password": true, "default_password": true,
	"private_key": true, "totp_secret": true, "recovery_codes": true, "credential": true,
	"seed": true, "otpauth_url": true, "cookie": true, "authorization": true,
	"enroll_token": true, "share_token": true, "jwt": true, "jwt_key": true,
}

// secretSuffixes catch variants such as smtp_password or relay_secret.
var secretSuffixes = []string{"_password", "_secret", "_token", "_private_key", "_passphrase"}

// tokenPattern matches panel API tokens anywhere in a string.
var tokenPattern = regexp.MustCompile(`rdp_[A-Za-z0-9]{20,}`)

// isSecretKey reports whether a JSON key names a secret value.
func isSecretKey(k string) bool {
	k = strings.ToLower(k)
	if secretKeys[k] {
		return true
	}
	for _, s := range secretSuffixes {
		if strings.HasSuffix(k, s) {
			return true
		}
	}
	return false
}

// redactValue walks a decoded JSON value and blanks secrets in place.
func redactValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if isSecretKey(k) {
				switch val.(type) {
				case nil, bool, float64, json.Number:
					// flags and counters (token_pending, has_password...) stay
				default:
					if s, ok := val.(string); ok && s == "" {
						continue
					}
					t[k] = Redacted
					continue
				}
			}
			t[k] = redactValue(val)
		}
		return t
	case []any:
		for i := range t {
			t[i] = redactValue(t[i])
		}
		return t
	case string:
		return tokenPattern.ReplaceAllString(t, "rdp_"+Redacted)
	default:
		return v
	}
}

// RedactJSON returns body with secret values replaced. Non-JSON input is
// returned with API tokens masked.
func RedactJSON(body []byte) []byte {
	var v any
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return []byte(tokenPattern.ReplaceAllString(string(body), "rdp_"+Redacted))
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(redactValue(v)); err != nil {
		return []byte(Redacted)
	}
	return bytes.TrimRight(buf.Bytes(), "\n")
}
