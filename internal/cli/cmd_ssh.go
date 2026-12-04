package cli

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gorilla/websocket"
)

// sshPort is envd's SSH server inside every sandbox.
const sshPort = 2222

const sshUsage = "usage: pilldrops ssh <id> [--setup] [-- <ssh args>]"

// cmdSSH opens a real SSH session, so scp, rsync and editors' remote modes
// work too: it authorizes this machine's key in the sandbox, writes a Host
// entry whose ProxyCommand is `pilldrops ssh-proxy`, then runs ssh. Without an
// ssh client or a key it falls back to connect, which is what `ssh` used to be.
func cmdSSH(c *cmdCtx, args []string) int {
	id, setupOnly, sshArgs := "", false, []string(nil)
	for i, a := range args {
		switch {
		case a == "--":
			sshArgs = args[i+1:]
		case a == "--setup":
			setupOnly = true
		case strings.HasPrefix(a, "-"), id != "":
			fmt.Fprintln(c.stderr, sshUsage)
			return ExitUsage
		default:
			id = a
		}
		if sshArgs != nil {
			break
		}
	}
	if id == "" {
		fmt.Fprintln(c.stderr, sshUsage)
		return ExitUsage
	}
	pub, keyErr := localPublicKey()
	sshBin, binErr := exec.LookPath("ssh")
	if keyErr != nil || binErr != nil {
		if setupOnly {
			if keyErr != nil {
				return c.fail(keyErr)
			}
			return c.fail(errors.New("no ssh client on this machine"))
		}
		if !c.quiet {
			fmt.Fprintln(c.stderr, "pilldrops ssh: no ssh client or key here, opening the web terminal instead (`ssh-keygen -t ed25519` enables real SSH)")
		}
		return cmdConnect(c, []string{id})
	}
	cl, err := c.client()
	if err != nil {
		return c.fail(err)
	}
	var sb struct {
		ID   string `json:"id"`
		Slug string `json:"slug"`
	}
	if err := cl.JSON("GET", "/v1/sandboxes/"+url.PathEscape(id), nil, &sb); err != nil {
		return c.fail(err)
	}
	if err := authorizeKey(cl, sb.ID, pub); err != nil {
		return c.fail(err)
	}
	host := sb.ID
	if sb.Slug != "" {
		host = sb.Slug
	}
	host += ".pilldrops"
	self, err := os.Executable()
	if err != nil {
		return c.fail(err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return c.fail(err)
	}
	if err := writeSSHHost(filepath.Join(home, ".ssh"), host, sb.ID, self); err != nil {
		return c.fail(fmt.Errorf("writing ~/.ssh config: %w", err))
	}
	if setupOnly {
		if c.jsonOut {
			printJSON(c.stdout, map[string]any{"id": sb.ID, "host": host})
		} else if !c.quiet {
			fmt.Fprintf(c.stdout, "ready: ssh %s   (scp, rsync and VS Code Remote-SSH use the same name)\n", host)
		}
		return ExitOK
	}
	cmd := exec.Command(sshBin, append([]string{host}, sshArgs...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode()
		}
		return c.fail(err)
	}
	return ExitOK
}

// cmdSSHProxy carries ssh's stdin and stdout to the sandbox's SSH port inside
// a WebSocket, the only kind of connection the platform's front passes.
func cmdSSHProxy(c *cmdCtx, args []string) int {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		fmt.Fprintln(c.stderr, "usage: pilldrops ssh-proxy <id>")
		return ExitUsage
	}
	cl, err := c.client()
	if err != nil {
		return c.fail(err)
	}
	id := args[0]
	tok, err := mintPreviewToken(cl, id, sshPort)
	if err != nil {
		return c.fail(err)
	}
	u, err := tunnelURL(cl.Base, id, sshPort, tok)
	if err != nil {
		return c.fail(err)
	}
	ws, resp, err := websocket.DefaultDialer.Dial(u, nil)
	if err != nil {
		if resp != nil && resp.StatusCode == 502 {
			return c.fail(hintedError{"the sandbox's SSH port did not answer",
				"a sandbox started before SSH existed has no server: create a new one, or use `pilldrops connect " + id + "`"})
		}
		return c.fail(err)
	}
	conn := &wsConn{ws: ws}
	go func() {
		_, _ = io.Copy(conn, os.Stdin)
		_ = conn.Close()
	}()
	_, _ = io.Copy(os.Stdout, conn)
	return ExitOK
}

// tunnelURL is the WebSocket for one guest port, on the same server the token came from.
func tunnelURL(base, id string, port int, token string) (string, error) {
	u, err := url.Parse(strings.TrimSuffix(base, "/") + "/tcp/" + url.PathEscape(id) + "/" + strconv.Itoa(port))
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	default:
		return "", fmt.Errorf("API URL has scheme %q, want http or https", u.Scheme)
	}
	u.RawQuery = "token=" + url.QueryEscape(token)
	return u.String(), nil
}

// localPublicKey is the first of the usual key files, reduced to type and key
// so it is safe to place inside a shell command.
func localPublicKey() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	for _, name := range []string{"id_ed25519.pub", "id_ecdsa.pub", "id_rsa.pub"} {
		b, err := os.ReadFile(filepath.Join(home, ".ssh", name))
		if err != nil {
			continue
		}
		if f := strings.Fields(string(b)); len(f) >= 2 && safeKeyField(f[0]) && safeKeyField(f[1]) {
			return f[0] + " " + f[1], nil
		}
	}
	return "", errors.New("no SSH key in ~/.ssh (id_ed25519, id_ecdsa or id_rsa): create one with `ssh-keygen -t ed25519`")
}

func safeKeyField(s string) bool {
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("+/=-@.", r)) {
			return false
		}
	}
	return s != ""
}

// authorizeKey appends pub to the sandbox's authorized_keys once.
func authorizeKey(cl *Client, id, pub string) error {
	script := fmt.Sprintf(`k='%s'; umask 077; mkdir -p "$HOME/.ssh" && touch "$HOME/.ssh/authorized_keys" && `+
		`{ grep -qxF "$k" "$HOME/.ssh/authorized_keys" || printf '%%s\n' "$k" >> "$HOME/.ssh/authorized_keys"; }`, pub)
	var res struct {
		ExitCode int    `json:"exit_code"`
		Stderr   string `json:"stderr"`
	}
	if err := cl.JSON("POST", "/v1/sandboxes/"+url.PathEscape(id)+"/exec",
		map[string]any{"cmd": script, "timeout": 30}, &res); err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("adding your key to the sandbox failed: %s", strings.TrimSpace(res.Stderr))
	}
	return nil
}

// writeSSHHost keeps one Host entry per sandbox in ~/.ssh/pilldrops_config and
// includes that file from ~/.ssh/config, so removing it undoes everything.
func writeSSHHost(dir, host, id, self string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	ours := filepath.Join(dir, "pilldrops_config")
	begin, end := "# >>> pilldrops "+host, "# <<< pilldrops "+host
	block := strings.Join([]string{begin,
		"Host " + host,
		"  User root",
		"  ProxyCommand " + strconv.Quote(self) + " ssh-proxy " + id,
		"  HostKeyAlias pilldrops-" + id,
		"  StrictHostKeyChecking accept-new",
		"  ServerAliveInterval 30",
		end, ""}, "\n")
	old, err := os.ReadFile(ours)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	text := string(old)
	if i := strings.Index(text, begin+"\n"); i >= 0 {
		if j := strings.Index(text[i:], end+"\n"); j >= 0 {
			text = text[:i] + text[i+j+len(end)+1:]
		}
	}
	if err := os.WriteFile(ours, []byte(text+block), 0o600); err != nil {
		return err
	}
	main := filepath.Join(dir, "config")
	cfg, err := os.ReadFile(main)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	include := "Include ~/.ssh/pilldrops_config"
	if strings.Contains(string(cfg), include) {
		return nil
	}
	// First, since an Include after a Host line would apply only to that host.
	return os.WriteFile(main, []byte(include+"\n\n"+string(cfg)), 0o600)
}
