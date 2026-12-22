package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// chatServer accepts a turn and answers the n-th events connection with
// streams[n]; a connection past the last finds nothing new.
type chatServer struct {
	mu      sync.Mutex
	sent    []map[string]any
	queries []string
}

func (cs *chatServer) start(t *testing.T, submit func(n int) (int, string), streams ...func(w http.ResponseWriter)) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/sandboxes/sb_1/agent/turns", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		cs.mu.Lock()
		cs.sent = append(cs.sent, body)
		n := len(cs.sent)
		cs.mu.Unlock()
		status, reply := 202, `{"turn_id":"t1","state":"queued","seq":4}`
		if submit != nil {
			status, reply = submit(n)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	})
	mux.HandleFunc("GET /v1/sandboxes/sb_1/agent/events", func(w http.ResponseWriter, r *http.Request) {
		cs.mu.Lock()
		cs.queries = append(cs.queries, r.URL.RawQuery)
		n := len(cs.queries) - 1
		cs.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		if n < len(streams) {
			streams[n](w)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func sse(w http.ResponseWriter, seq int, typ, turn, payload string) {
	fmt.Fprintf(w, "id: %d\ndata: {\"seq\":%d,\"type\":%q,\"turn_id\":%q,\"payload\":%s}\n\n", seq, seq, typ, turn, payload)
	w.(http.Flusher).Flush()
}

func TestChatStreamsTheReplyOfItsOwnTurn(t *testing.T) {
	fastAgentPolling(t)
	stream := func(w http.ResponseWriter) {
		fmt.Fprint(w, ": keepalive\n\n")
		sse(w, 5, "turn.output", "t0", `{"text":"another chat"}`)
		sse(w, 6, "turn.started", "t1", `{}`)
		sse(w, 7, "turn.output", "t1", `{"text":"hello ","stream":"stdout"}`)
		sse(w, 8, "turn.output", "t1", `{"text":"a warning","stream":"stderr"}`)
		sse(w, 9, "turn.output", "t1", `{"text":"world"}`)
		sse(w, 10, "turn.finished", "t1", `{"exit_code":0}`)
	}
	var cs chatServer
	srv := cs.start(t, nil, stream)
	code, out, errS := authedCLI(t, srv, "chat", "sb_1", "say hi")
	if code != ExitOK || out != "hello world\n" {
		t.Fatalf("exit %d stdout %q stderr %q", code, out, errS)
	}
	if cs.sent[0]["message"] != "say hi" || cs.sent[0]["mode"] != "guided" || cs.queries[0] != "since_seq=4" {
		t.Fatalf("sent %v, queried %v", cs.sent, cs.queries)
	}

	if !strings.Contains(errS, "a warning") {
		t.Fatalf("stderr %q", errS)
	}

	var cs2 chatServer
	srv = cs2.start(t, nil, stream)
	code, out, errS = authedCLI(t, srv, "--json", "chat", "sb_1", "say hi", "--autonomous")
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil || code != ExitOK || got["reply"] != "hello world" || got["turn_id"] != "t1" {
		t.Fatalf("--json exit %d stdout %q stderr %q", code, out, errS)
	}
	if cs2.sent[0]["mode"] != "autonomous" || errS != "" {
		t.Fatalf("sent %v stderr %q", cs2.sent, errS)
	}
}

func TestChatResumesADroppedStreamWithoutRepeating(t *testing.T) {
	fastAgentPolling(t)
	var cs chatServer
	srv := cs.start(t, nil,
		func(w http.ResponseWriter) { sse(w, 5, "turn.output", "t1", `{"text":"part one, "}`) },
		func(w http.ResponseWriter) {},
		func(w http.ResponseWriter) {
			sse(w, 6, "turn.output", "t1", `{"text":"part two"}`)
			sse(w, 7, "turn.finished", "t1", `{"exit_code":0}`)
		})
	code, out, errS := authedCLI(t, srv, "chat", "sb_1", "go")
	if code != ExitOK || out != "part one, part two\n" {
		t.Fatalf("exit %d stdout %q stderr %q", code, out, errS)
	}
	want := []string{"since_seq=4", "since_seq=5", "since_seq=5"}
	if strings.Join(cs.queries, " ") != strings.Join(want, " ") {
		t.Fatalf("queries %v, want %v", cs.queries, want)
	}
}

func TestChatGivesUpOnAStreamThatNeverMovesAndNamesTheTurn(t *testing.T) {
	fastAgentPolling(t)
	var cs chatServer
	srv := cs.start(t, nil)
	code, _, errS := authedCLI(t, srv, "chat", "sb_1", "go")
	if code != ExitAPI || !strings.Contains(errS, "pilldrops agent turn sb_1 t1") || len(cs.queries) != 5 {
		t.Fatalf("exit %d, %d connections, stderr %q", code, len(cs.queries), errS)
	}
}

func TestChatFailedTurnExitsNonZeroWithTheReason(t *testing.T) {
	fastAgentPolling(t)
	failed := func(w http.ResponseWriter) {
		sse(w, 5, "turn.output", "t1", `{"text":"error: no API key\n","stream":"stderr"}`)
		sse(w, 6, "turn.failed", "t1", `{"exit_code":2}`)
	}
	var cs chatServer
	srv := cs.start(t, nil, failed)
	code, out, errS := authedCLI(t, srv, "chat", "sb_1", "go")
	if code != ExitAPI || out != "" || !strings.Contains(errS, "error: no API key") || !strings.Contains(errS, "turn t1 failed") {
		t.Fatalf("exit %d stdout %q stderr %q", code, out, errS)
	}

	var cs2 chatServer
	srv = cs2.start(t, nil, failed)
	code, out, errS = authedCLI(t, srv, "--json", "chat", "sb_1", "go")
	var got map[string]any
	if err := json.Unmarshal([]byte(errS), &got); err != nil || code != ExitAPI || out != "" ||
		got["error"] != "turn t1 failed: error: no API key" {
		t.Fatalf("--json exit %d stdout %q stderr %q", code, out, errS)
	}

	var cs3 chatServer
	srv = cs3.start(t, nil, func(w http.ResponseWriter) {
		sse(w, 5, "turn.output", "t1", `{"text":"half"}`)
		sse(w, 6, "turn.interrupted", "t1", `{"exit_code":-1,"note":"stopped on request"}`)
	})
	code, out, errS = authedCLI(t, srv, "chat", "sb_1", "go")
	if code != ExitAPI || out != "half\n" || !strings.Contains(errS, "turn t1 interrupted: stopped on request") {
		t.Fatalf("interrupted: exit %d stdout %q stderr %q", code, out, errS)
	}
}

// A refusal of the stream itself, a deleted sandbox say, ends the wait at once.
func TestChatStopsWhenTheStreamIsRefused(t *testing.T) {
	fastAgentPolling(t)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/sandboxes/sb_1/agent/turns", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(202)
		_, _ = w.Write([]byte(`{"turn_id":"t1","seq":4}`))
	})
	calls := 0
	mux.HandleFunc("GET /v1/sandboxes/sb_1/agent/events", func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"error":"sandbox not found","code":"agent_not_supported"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	code, _, errS := authedCLI(t, srv, "chat", "sb_1", "go")
	if code != ExitAPI || calls != 1 || !strings.Contains(errS, "agent_not_supported") {
		t.Fatalf("exit %d, %d calls, stderr %q", code, calls, errS)
	}
}

// A long wait held open by keepalives, on an approval say, is not given up on.
func TestChatKeepsWaitingThroughKeepalives(t *testing.T) {
	fastAgentPolling(t)
	alive := func(w http.ResponseWriter) { fmt.Fprint(w, ": keepalive\n\n") }
	var cs chatServer
	srv := cs.start(t, nil, alive, alive, alive, alive, alive, alive, func(w http.ResponseWriter) {
		sse(w, 5, "turn.output", "t1", `{"text":"done"}`)
		sse(w, 6, "turn.finished", "t1", `{"exit_code":0}`)
	})
	code, out, errS := authedCLI(t, srv, "chat", "sb_1", "go")
	if code != ExitOK || out != "done\n" {
		t.Fatalf("exit %d stdout %q stderr %q", code, out, errS)
	}
}

// A workstation just woken may not have its agent supervisor up yet.
func TestChatRetriesAnUnreachableAgentBeforeFallingBack(t *testing.T) {
	fastAgentPolling(t)
	var cs chatServer
	srv := cs.start(t, func(n int) (int, string) {
		if n < 3 {
			return 503, `{"error":"starting","code":"agent_unreachable"}`
		}
		return 202, `{"turn_id":"t1","seq":4}`
	}, func(w http.ResponseWriter) { sse(w, 5, "turn.finished", "t1", `{"exit_code":0}`) })
	if code, _, errS := authedCLI(t, srv, "chat", "sb_1", "go"); code != ExitOK || len(cs.sent) != 3 {
		t.Fatalf("exit %d, %d submits, stderr %q", code, len(cs.sent), errS)
	}
}

// Without --autonomous a turn is guided; an agent with no approval gate refuses
// that, and the turn runs supervised as the blocking call's did.
func TestChatFallsBackToSupervisedWithoutAnApprovalGate(t *testing.T) {
	fastAgentPolling(t)
	var cs chatServer
	srv := cs.start(t, func(n int) (int, string) {
		if n == 1 {
			return 409, `{"error":"this agent cannot run in that mode: no gate"}`
		}
		return 202, `{"turn_id":"t1","seq":4}`
	}, func(w http.ResponseWriter) { sse(w, 5, "turn.finished", "t1", `{"exit_code":0}`) })
	code, out, errS := authedCLI(t, srv, "chat", "sb_1", "go")
	if code != ExitOK || len(cs.sent) != 2 || cs.sent[1]["mode"] != "supervised" {
		t.Fatalf("exit %d sent %v stderr %q", code, cs.sent, errS)
	}
	if out != "(the agent finished without printing anything)\n" {
		t.Fatalf("stdout %q", out)
	}
}

// A connection that goes silent, with no keepalive, is a dropped one.
func TestChatReconnectsWhenTheStreamGoesSilent(t *testing.T) {
	fastAgentPolling(t)
	idle := chatStreamIdle
	chatStreamIdle = 50 * time.Millisecond
	t.Cleanup(func() { chatStreamIdle = idle })
	release := make(chan struct{})
	var cs chatServer
	srv := cs.start(t, nil,
		func(w http.ResponseWriter) {
			sse(w, 5, "turn.output", "t1", `{"text":"part one, "}`)
			<-release
		},
		func(w http.ResponseWriter) {
			sse(w, 6, "turn.output", "t1", `{"text":"part two"}`)
			sse(w, 7, "turn.finished", "t1", `{"exit_code":0}`)
		})
	defer close(release)
	code, out, errS := authedCLI(t, srv, "chat", "sb_1", "go")
	if code != ExitOK || out != "part one, part two\n" || cs.queries[1] != "since_seq=5" {
		t.Fatalf("exit %d stdout %q stderr %q queries %v", code, out, errS, cs.queries)
	}
}

// The transcript comes from the agent's turns, newest first on the wire, and
// reads oldest first as the old /chat transcript did.
func TestChatHistoryReadsTheAgentTurns(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/sandboxes/sb_1/agent/turns", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"served_from":"node","turns":[
			{"id":"t3","request":"still going","state":"running","queued_at":"2026-12-22T10:02:00Z"},
			{"id":"t2","request":"break it","state":"failed","error":"no API key","queued_at":"2026-12-22T10:01:00Z","ended_at":"2026-12-22T10:01:05Z"},
			{"id":"t1","request":"say hi","state":"done","response":"hi","queued_at":"2026-12-22T10:00:00Z","ended_at":"2026-12-22T10:00:09Z"}]}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	code, out, errS := authedCLI(t, srv, "--json", "chat", "sb_1", "--limit", "4")
	var got []map[string]string
	if err := json.Unmarshal([]byte(out), &got); err != nil || code != ExitOK {
		t.Fatalf("exit %d stdout %q stderr %q", code, out, errS)
	}
	want := []string{"agent hi 2026-12-22T10:00:09Z", "user break it 2026-12-22T10:01:00Z",
		"agent no API key 2026-12-22T10:01:05Z", "user still going 2026-12-22T10:02:00Z"}
	var lines []string
	for _, m := range got {
		lines = append(lines, m["role"]+" "+m["text"]+" "+m["at"])
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("messages\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}

	code, out, errS = authedCLI(t, srv, "chat", "sb_1")
	if code != ExitOK || !strings.Contains(out, "say hi") || strings.Index(out, "say hi") > strings.Index(out, "still going") {
		t.Fatalf("exit %d stdout %q stderr %q", code, out, errS)
	}
}

func TestChatHistoryOfAPlainSandboxReadsTheOldTranscript(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/sandboxes/sb_1/agent/turns", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"error":"sandbox not found","code":"agent_not_supported"}`))
	})
	mux.HandleFunc("GET /v1/sandboxes/sb_1/chat", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"messages":[]}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	if code, out, errS := authedCLI(t, srv, "--json", "chat", "sb_1"); code != ExitOK {
		t.Fatalf("exit %d stdout %q stderr %q", code, out, errS)
	}
}
