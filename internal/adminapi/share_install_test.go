package adminapi

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bropines/rdpanel/internal/clientdl"
	"github.com/bropines/rdpanel/internal/store"
)

func TestShareInstallScripts(t *testing.T) {
	e := newShareEnv(t, true)
	e.files.res.Release.Assets = append(e.files.res.Release.Assets,
		clientdl.Asset{ID: "linux-deb-x64", Name: "rustdesk-1.5.0-x86_64.deb", URL: "https://github.com/x.deb", SHA256: "ab12"},
		clientdl.Asset{ID: "linux-rpm-arm64", Name: "rustdesk-1.5.0.aarch64.rpm", URL: "https://github.com/x.rpm"})
	admin, _ := e.as("root", store.RoleAdmin)
	code, link, _ := admin.do(http.MethodPost, "/share-links", map[string]any{"label": "x"})
	want(t, "create", code, 201, link)
	tok := tokenOf(t, link)
	base := "http://panel.test/s/" + tok

	code, ps, resp := e.get("/s/"+tok+"/install.ps1", nil)
	if code != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/plain") || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("ps1: %d %v", code, resp.Header)
	}
	for _, s := range []string{"$link = '" + base + "'", "$cfg = '", `"$link/windows/$arch"`, "& $exe --config $cfg", "-Verb RunAs"} {
		if !strings.Contains(ps, s) {
			t.Fatalf("ps1 lacks %q:\n%s", s, ps)
		}
	}
	if strings.Contains(ps, "ice-servers") {
		t.Fatalf("ps1 without ICE servers configured: %s", ps)
	}

	code, sh, _ := e.get("/s/"+tok+"/install.sh", nil)
	if code != 200 || !strings.HasPrefix(sh, "#!/bin/sh\n") || !strings.HasSuffix(sh, "main \"$@\"\n") {
		t.Fatalf("sh: %d\n%s", code, sh)
	}
	for _, s := range []string{
		"linux-deb-x64) echo 'https://github.com/x.deb ab12' ;;",
		"linux-rpm-arm64) echo 'https://github.com/x.rpm ' ;;",
		"macos-arm64) echo 'https://github.com/x.dmg ' ;;",
		`$SUDO "$BIN" --config "$CFG"`,
	} {
		if !strings.Contains(sh, s) {
			t.Fatalf("sh lacks %q:\n%s", s, sh)
		}
	}
	if strings.Contains(sh, "windows-x64") {
		t.Fatalf("sh lists Windows assets:\n%s", sh)
	}

	// Revoked and unknown links fail loudly in the shell that runs them.
	if code, body, _ := e.get("/s/AAAAAAAAAAAAAAAAAAAAAA/install.sh", nil); code != 404 || !strings.Contains(body, "exit 1") {
		t.Fatalf("unknown sh: %d %s", code, body)
	}
	id := int64(link["id"].(float64))
	if code, m, _ := admin.do(http.MethodDelete, "/share-links/"+itoa(id), nil); code != 204 {
		t.Fatalf("revoke: %d %v", code, m)
	}
	if code, body, _ := e.get("/s/"+tok+"/install.ps1", nil); code != http.StatusGone || !strings.HasPrefix(body, "throw ") {
		t.Fatalf("revoked ps1: %d %s", code, body)
	}
	if code, _, _ := e.get("/s/"+tok+"/install.bat", nil); code != 404 {
		t.Fatalf("other extension: %d", code)
	}
}

func TestInstallScriptQuoting(t *testing.T) {
	ps := installPS1("https://p.test/s/T", "cfg", "turn:a.test?x='1'")
	if !strings.Contains(ps, `$ice = 'turn:a.test?x=''1'''`) || !strings.Contains(ps, "--option ice-servers $ice") {
		t.Fatalf("ps1 ice:\n%s", ps)
	}
	sh := installSH("https://p.test/s/T", "cfg", "turn:a'b", nil)
	if !strings.Contains(sh, `ICE='turn:a'\''b'`) {
		t.Fatalf("sh ice:\n%s", sh)
	}
}

// TestInstallScriptSyntax parses both scripts with the real shells when they
// are installed.
func TestInstallScriptSyntax(t *testing.T) {
	assets := []clientdl.Asset{{ID: "linux-deb-x64", URL: "https://github.com/x.deb", SHA256: "ab"}, {ID: "macos-x64", URL: "https://github.com/x.dmg"}}
	dir := t.TempDir()
	if sh, err := exec.LookPath("sh"); err == nil {
		f := filepath.Join(dir, "install.sh")
		if err := os.WriteFile(f, []byte(installSH("https://p.test/s/T", "cfg=", "turn:x", assets)), 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(sh, "-n", f).CombinedOutput(); err != nil {
			t.Fatalf("sh -n: %v\n%s", err, out)
		}
	}
	for _, ps := range []string{"pwsh", "powershell"} {
		bin, err := exec.LookPath(ps)
		if err != nil {
			continue
		}
		f := filepath.Join(dir, "install.ps1")
		if err := os.WriteFile(f, []byte(installPS1("https://p.test/s/T", "cfg=", "turn:x")), 0o600); err != nil {
			t.Fatal(err)
		}
		check := "$e=$null; [void][System.Management.Automation.Language.Parser]::ParseFile('" + f + "',[ref]$null,[ref]$e); if ($e) { $e | ForEach-Object { $_.ToString() }; exit 1 }"
		if out, err := exec.Command(bin, "-NoProfile", "-NonInteractive", "-Command", check).CombinedOutput(); err != nil {
			t.Fatalf("%s parse: %v\n%s", ps, err, out)
		}
		break
	}
}
