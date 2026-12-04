package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Running ssh setup twice, or for a second sandbox, keeps one block per host
// and one Include, placed before any Host line the user already had.
func TestWriteSSHHostIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte("Host work\n  User me\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, step := range [][2]string{{"a.pilldrops", "sb-a"}, {"a.pilldrops", "sb-a"}, {"b.pilldrops", "sb-b"}} {
		if err := writeSSHHost(dir, step[0], step[1], "/usr/local/bin/pilldrops"); err != nil {
			t.Fatal(err)
		}
	}
	cfg, _ := os.ReadFile(filepath.Join(dir, "config"))
	if !strings.HasPrefix(string(cfg), "Include ~/.ssh/pilldrops_config\n") || strings.Count(string(cfg), "Include") != 1 {
		t.Errorf("config must start with exactly one Include:\n%s", cfg)
	}
	if !strings.Contains(string(cfg), "Host work\n  User me\n") {
		t.Errorf("the user's own entries were lost:\n%s", cfg)
	}
	ours, _ := os.ReadFile(filepath.Join(dir, "pilldrops_config"))
	for host, n := range map[string]int{"Host a.pilldrops\n": 1, "Host b.pilldrops\n": 1} {
		if got := strings.Count(string(ours), host); got != n {
			t.Errorf("%q appears %d times, want %d:\n%s", host, got, n, ours)
		}
	}
	if !strings.Contains(string(ours), `ProxyCommand "/usr/local/bin/pilldrops" ssh-proxy sb-a`) {
		t.Errorf("no ProxyCommand for sb-a:\n%s", ours)
	}
}

func TestTunnelURLUsesTheAPIServer(t *testing.T) {
	got, err := tunnelURL("https://pilldrops.com/", "sb-1", 2222, "a b")
	if err != nil {
		t.Fatal(err)
	}
	if want := "wss://pilldrops.com/tcp/sb-1/2222?token=a+b"; got != want {
		t.Errorf("tunnelURL = %q, want %q", got, want)
	}
}

// The key goes inside a single-quoted shell string, so nothing that could end it may pass.
func TestSafeKeyFieldRefusesShellText(t *testing.T) {
	for s, want := range map[string]bool{
		"ssh-ed25519": true, "AAAAC3NzaC1lZDI1NTE5AAAAI+/=": true,
		"": false, "a'b": false, "a b": false, "$(id)": false,
	} {
		if got := safeKeyField(s); got != want {
			t.Errorf("safeKeyField(%q) = %v, want %v", s, got, want)
		}
	}
}
