package cli

import (
	"fmt"
	"os"
	"runtime"
	"strings"
)

// agentMarkers are the variables coding agents set in the shells they run
// commands in, checked after the shared AI_AGENT / AGENT convention.
var agentMarkers = []struct{ env, name string }{
	{"CLAUDECODE", "claude-code"},
	{"CURSOR_AGENT", "cursor"},
	{"GEMINI_CLI", "gemini-cli"},
	{"CODEX_SANDBOX", "codex"},
}

// detectAgent names the coding agent this CLI runs under, or "" when a person
// runs it. A falsy AI_AGENT or AGENT opts out.
func detectAgent(getenv func(string) string) string {
	for _, env := range []string{"AI_AGENT", "AGENT"} {
		v := strings.TrimSpace(getenv(env))
		switch strings.ToLower(v) {
		case "":
			continue
		case "0", "false", "no", "off":
			return ""
		case "1", "true", "yes", "on":
			return "unknown"
		}
		return agentName(v)
	}
	for _, m := range agentMarkers {
		if getenv(m.env) != "" {
			return m.name
		}
	}
	return ""
}

// agentName keeps the leading name of a value such as
// "claude-code_2-1-296_agent", so the header stays one short token.
func agentName(v string) string {
	v = strings.ToLower(v)
	if i := strings.IndexAny(v, "_ /;()"); i > 0 {
		v = v[:i]
	}
	return v
}

// userAgent tells the server which CLI version sent a request and, when a
// coding agent runs it, which one.
func userAgent() string {
	ua := fmt.Sprintf("pilldrops-cli/%s (%s/%s)", Version, runtime.GOOS, runtime.GOARCH)
	if a := detectAgent(os.Getenv); a != "" {
		ua += " agent/" + a
	}
	return ua
}

// createClient is the client tag a sandbox create carries.
func createClient() string {
	if detectAgent(os.Getenv) != "" {
		return "cli-agent"
	}
	return "cli"
}
