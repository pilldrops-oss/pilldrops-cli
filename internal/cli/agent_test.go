package cli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDetectAgent(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"a person", nil, ""},
		{"shared convention names the agent", map[string]string{"AI_AGENT": "claude-code_2-1-296_agent"}, "claude-code"},
		{"AGENT works too", map[string]string{"AGENT": "Amp"}, "amp"},
		{"truthy value without a name", map[string]string{"AGENT": "1"}, "unknown"},
		{"falsy value opts out over a marker", map[string]string{"AI_AGENT": "0", "CLAUDECODE": "1"}, ""},
		{"Claude Code marker", map[string]string{"CLAUDECODE": "1"}, "claude-code"},
		{"Cursor marker", map[string]string{"CURSOR_AGENT": "1"}, "cursor"},
		{"convention wins over a marker", map[string]string{"AI_AGENT": "codex", "CURSOR_AGENT": "1"}, "codex"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := detectAgent(func(k string) string { return c.env[k] }); got != c.want {
				t.Fatalf("detectAgent = %q, want %q", got, c.want)
			}
		})
	}
}

func TestRequestsCarryTheCLIUserAgent(t *testing.T) {
	t.Setenv("AI_AGENT", "cursor")
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	if err := (&Client{Base: srv.URL, Key: "k"}).JSON("GET", "/v1/x", nil, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "pilldrops-cli/"+Version+" (") || !strings.HasSuffix(got, " agent/cursor") {
		t.Fatalf("User-Agent = %q", got)
	}
	if createClient() != "cli-agent" {
		t.Fatalf("createClient under an agent = %q, want cli-agent", createClient())
	}
}
