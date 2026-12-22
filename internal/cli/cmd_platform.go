package cli

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"
)

func volumeVerbs() []apiVerb {
	return []apiVerb{
		{sub: "create", args: "[name] --size-mb N", optional: 1, method: "POST", path: "/v1/volumes", flags: func(fs *flag.FlagSet) func(*verbCall) error {
			size := fs.Int("size-mb", 0, "size in MB (the server's limits apply)")
			return func(v *verbCall) error {
				if *size <= 0 {
					return errors.New("--size-mb is required")
				}
				body := map[string]any{"size_mb": *size}
				if len(v.pos) == 1 {
					body["name"] = v.pos[0]
				}
				v.body = body
				return nil
			}
		}},
		{sub: "list", method: "GET", path: "/v1/volumes", rows: "volumes", cols: []string{"id", "name", "size_mb", "node_id", "attached_to"}},
		{sub: "get", args: "<id>", method: "GET", path: "/v1/volumes/%s"},
		{sub: "rm", args: "<id> --confirm", method: "DELETE", path: "/v1/volumes/%s", confirm: true},
	}
}

func cronVerbs() []apiVerb {
	return []apiVerb{
		{sub: "list", method: "GET", path: "/v1/cron", rows: "jobs", cols: []string{"id", "name", "sandbox_id", "schedule", "enabled", "next_run_at", "command"}},
		{sub: "create", args: "<sandbox> <schedule> <command> [--name N] [--timezone Z] [--agent-mode guided|autonomous]", method: "POST", path: "/v1/cron", flags: func(fs *flag.FlagSet) func(*verbCall) error {
			name := fs.String("name", "", "label for the job")
			zone := fs.String("timezone", "", "IANA zone the schedule is read in; default UTC")
			mode := fs.String("agent-mode", "", "run the command as an agent prompt: guided or autonomous")
			return func(v *verbCall) error {
				// The control plane routes a job by the id in the body, and only
				// path segments get their slug resolved.
				body := map[string]any{"sandbox_id": canonicalSandboxID(v.cl, v.pos[0]), "schedule": v.pos[1], "command": v.pos[2]}
				for field, val := range map[string]string{"name": *name, "timezone": *zone, "agent_mode": *mode} {
					if val != "" {
						body[field] = val
					}
				}
				v.body = body
				return nil
			}
		}},
		{sub: "rm", args: "<id> --confirm", method: "DELETE", path: "/v1/cron/%s", confirm: true},
		// A job that ran and failed is a 200 that says so in status.
		{sub: "run", args: "<id>", method: "POST", path: "/v1/cron/%s/run", failed: statusNot("ok"), flags: func(*flag.FlagSet) func(*verbCall) error {
			return func(v *verbCall) error {
				slow(v.cl)
				return nil
			}
		}},
		{sub: "toggle", args: "<id> --on|--off", method: "POST", path: "/v1/cron/%s/toggle", flags: func(fs *flag.FlagSet) func(*verbCall) error {
			enabled := onOff(fs, "on", "off", "enable or disable the job")
			return func(v *verbCall) error {
				on, err := enabled()
				v.body = map[string]any{"enabled": on}
				return err
			}
		}},
	}
}

func webhookVerbs() []apiVerb {
	return []apiVerb{
		{sub: "list", method: "GET", path: "/v1/webhooks", rows: "webhooks", cols: []string{"id", "url", "events", "enabled", "last_status", "consecutive_failures"}},
		{sub: "add", args: "<url> --event E ...", method: "POST", path: "/v1/webhooks", flags: webhookFlags(0)},
		{sub: "rm", args: "<id> --confirm", method: "DELETE", path: "/v1/webhooks/%s", confirm: true},
		{sub: "test", args: "<id>", method: "POST", path: "/v1/webhooks/%s/test",
			failed: func(obj map[string]any) bool { return obj["ok"] != true }},
		{sub: "toggle", args: "<id> --on|--off", method: "POST", path: "/v1/webhooks/%s/toggle", flags: func(fs *flag.FlagSet) func(*verbCall) error {
			enabled := onOff(fs, "on", "off", "deliver events or hold them")
			return func(v *verbCall) error {
				on, err := enabled()
				v.body = map[string]any{"enabled": on}
				return err
			}
		}},
		{sub: "deliveries", method: "GET", path: "/v1/webhooks/deliveries", rows: "deliveries", cols: []string{"id", "webhook_id", "event_type", "sandbox_id", "state", "attempts", "last_status", "created_at"}},
	}
}

func functionVerbs() []apiVerb {
	return []apiVerb{
		{sub: "list", method: "GET", path: "/v1/functions", rows: "functions", cols: []string{"name", "template", "start", "port", "replicas", "invokes"}},
		{sub: "create", args: "<name> --start CMD [--template T] [--port N] [--vcpu N] [--mem MB] [--max-replicas N] [--replica-concurrency N] [--idle-timeout SECS] [--public] [--env K=V ...] [--file local[:remote] ...]", method: "POST", path: "/v1/functions", flags: functionCreateFlags},
		{sub: "update", args: "<name> [--start CMD] [--port N] [--vcpu N] [--mem MB] [--max-replicas N] [--replica-concurrency N] [--idle-timeout SECS] [--public|--private] [--env K=V ...] [--file local[:remote] ...]", method: "PUT", path: "/v1/functions/%s", flags: functionUpdateFlags},
		{sub: "rename", args: "<name> <new-name>", method: "POST", path: "/v1/functions/%s/rename", flags: func(*flag.FlagSet) func(*verbCall) error {
			return func(v *verbCall) error {
				v.body = map[string]any{"name": v.pos[1]}
				return nil
			}
		}, text: func(v *verbCall, _ map[string]any) {
			fmt.Fprintf(v.c.stdout, "renamed %s to %s; the old invoke URL keeps working for 7 days\n", v.pos[0], v.pos[1])
		}},
		{sub: "deployments", args: "<name>", method: "GET", path: "/v1/functions/%s/deployments", rows: "deployments", cols: []string{"id", "at", "by", "files", "bytes", "rollback_of"}},
		{sub: "rollback", args: "<name> <deployment>", method: "POST", path: "/v1/functions/%s/deployments/%s/rollback"},
		{sub: "get", args: "<name>", method: "GET", path: "/v1/functions/%s"},
		{sub: "code", args: "<name>", method: "GET", path: "/v1/functions/%s/code", rows: "files", text: func(v *verbCall, obj map[string]any) {
			files, _ := obj["files"].([]any)
			for _, f := range files {
				file, _ := f.(map[string]any)
				fmt.Fprintf(v.c.stdout, "==> %s\n%s\n", str(file["path"]), str(file["content"]))
			}
		}},
		{sub: "logs", args: "<name>", method: "GET", path: "/v1/functions/%s/logs?limit=500", text: func(v *verbCall, obj map[string]any) {
			printField("lines")(v, obj)
			if note := str(obj["note"]); note != "" && !v.c.quiet {
				fmt.Fprintln(v.c.stderr, "pilldrops: "+note)
			}
		}},
		{sub: "metrics", args: "<name>", method: "GET", path: "/v1/functions/%s/metrics"},
		{sub: "rm", args: "<name> --confirm", method: "DELETE", path: "/v1/functions/%s", confirm: true},
	}
}

func functionCreateFlags(fs *flag.FlagSet) func(*verbCall) error {
	start := fs.String("start", "", "command that serves the function")
	template := fs.String("template", "", "template id; default the server's first")
	port := fs.Int("port", 0, "port the command listens on")
	vcpu := fs.Int("vcpu", 0, "vCPUs (0 = template default)")
	mem := fs.Int("mem", 0, "memory MB (0 = template default)")
	replicas := fs.Int("max-replicas", 0, "burst ceiling (0 = default)")
	perReplica := fs.Int("replica-concurrency", 0, "requests one replica serves at once, 1 to 100 (0 = default)")
	idle := fs.Int("idle-timeout", 0, "seconds without an invoke before the last replica stops (0 = keep one warm)")
	public := fs.Bool("public", false, "invokable without a key at /v1/public/functions/{public_id}/invoke")
	var env, files stringList
	fs.Var(&env, "env", "environment variable KEY=VAL, repeatable")
	fs.Var(&files, "file", "local file to include as local[:remote], repeatable")
	return func(v *verbCall) error {
		vars, err := envMap(env)
		if err != nil {
			return err
		}
		specs := []map[string]string{}
		for _, f := range files {
			spec, err := readFileSpec(f)
			if err != nil {
				return err
			}
			specs = append(specs, spec)
		}
		v.body = map[string]any{
			"name": v.pos[0], "template": *template, "start": *start, "port": *port,
			"vcpu": *vcpu, "memory_mb": *mem, "max_replicas": *replicas, "replica_concurrency": *perReplica,
			"idle_timeout": *idle, "public": *public, "env": vars, "files": specs,
		}
		return nil
	}
}

// functionUpdateFlags sends only the flags given: the server keeps every field left out.
func functionUpdateFlags(fs *flag.FlagSet) func(*verbCall) error {
	start := fs.String("start", "", "command that serves the function")
	// Keyed by flag name; each sets the body field beside it.
	ints := map[string]struct {
		field string
		v     *int
	}{
		"port":                {"port", fs.Int("port", 0, "port the command listens on")},
		"vcpu":                {"vcpu", fs.Int("vcpu", 0, "vCPUs")},
		"mem":                 {"memory_mb", fs.Int("mem", 0, "memory MB")},
		"max-replicas":        {"max_replicas", fs.Int("max-replicas", 0, "burst ceiling")},
		"replica-concurrency": {"replica_concurrency", fs.Int("replica-concurrency", 0, "requests one replica serves at once, 1 to 100")},
		"idle-timeout":        {"idle_timeout", fs.Int("idle-timeout", 0, "seconds without an invoke before the last replica stops; 0 keeps one warm")},
	}
	public := fs.Bool("public", false, "make it invokable without a key")
	private := fs.Bool("private", false, "turn key-less invoke off; turning it on again gives a new URL")
	var env, files stringList
	fs.Var(&env, "env", "environment variable KEY=VAL, repeatable; replaces the stored set")
	fs.Var(&files, "file", "local file to deploy as local[:remote], repeatable")
	return func(v *verbCall) error {
		body := map[string]any{}
		if flagWasSet(fs, "start") {
			body["start"] = *start
		}
		for name, f := range ints {
			if flagWasSet(fs, name) {
				body[f.field] = *f.v
			}
		}
		if *public && *private {
			return fmt.Errorf("give at most one of --public and --private")
		}
		if *public || *private {
			body["public"] = *public
		}
		if len(env) > 0 {
			vars, err := envMap(env)
			if err != nil {
				return err
			}
			body["env"] = vars
		}
		if len(files) > 0 {
			specs := []map[string]string{}
			for _, f := range files {
				spec, err := readFileSpec(f)
				if err != nil {
					return err
				}
				specs = append(specs, spec)
			}
			body["files"] = specs
		}
		if len(body) == 0 {
			return fmt.Errorf("nothing to change: pass at least one flag")
		}
		v.body = body
		return nil
	}
}

func projectVerbs() []apiVerb {
	return []apiVerb{
		{sub: "list", method: "GET", path: "/v1/projects", rows: "projects", cols: []string{"id", "name", "created_at", "last_run_at"}},
		{sub: "create", args: "<name> [--plan TEXT]", method: "POST", path: "/v1/projects", flags: func(fs *flag.FlagSet) func(*verbCall) error {
			plan := fs.String("plan", "", "the project's plan, stored as given")
			return func(v *verbCall) error {
				v.body = map[string]any{"name": v.pos[0], "plan": *plan}
				return nil
			}
		}},
		{sub: "get", args: "<id>", method: "GET", path: "/v1/projects/%s"},
		{sub: "rm", args: "<id> --confirm", method: "DELETE", path: "/v1/projects/%s", confirm: true},
		{sub: "runs", args: "<id>", method: "GET", path: "/v1/projects/%s/runs", rows: "runs", cols: []string{"id", "started_at", "ended_at", "services"}},
		{sub: "run", args: "<id> [--service service:sandbox ...]", method: "POST", path: "/v1/projects/%s/runs", flags: func(fs *flag.FlagSet) func(*verbCall) error {
			var services stringList
			fs.Var(&services, "service", "planned service and the sandbox carrying it, repeatable")
			return func(v *verbCall) error {
				rows := []map[string]string{}
				for _, s := range services {
					service, sandbox, ok := strings.Cut(s, ":")
					if !ok || service == "" || sandbox == "" {
						return fmt.Errorf("--service %q is not service:sandbox", s)
					}
					rows = append(rows, map[string]string{"service_id": service, "sandbox_id": canonicalSandboxID(v.cl, sandbox)})
				}
				v.body = map[string]any{"services": rows}
				return nil
			}
		}},
	}
}

func threadVerbs() []apiVerb {
	return []apiVerb{
		{sub: "list", method: "GET", path: "/v1/threads", rows: "threads", cols: []string{"id", "title", "updated_at"}},
		{sub: "create", args: "[--title T]", method: "POST", path: "/v1/threads", flags: func(fs *flag.FlagSet) func(*verbCall) error {
			title := fs.String("title", "", "name for the thread")
			return func(v *verbCall) error {
				v.body = map[string]any{"title": *title}
				return nil
			}
		}},
		{sub: "get", args: "<id>", method: "GET", path: "/v1/threads/%s"},
		{sub: "rm", args: "<id> --confirm", method: "DELETE", path: "/v1/threads/%s", confirm: true},
	}
}

func integrationVerbs() []apiVerb {
	return []apiVerb{{method: "GET", path: "/v1/integrations", rows: "servers", envelope: true,
		cols: []string{"id", "name", "category", "env_keys"}}}
}

func chatVerbs() []apiVerb {
	return []apiVerb{{args: "<id> [message] [--autonomous] [--limit N]", optional: 1, method: "GET", path: "/v1/sandboxes/%s/chat",
		rows: "messages", cols: []string{"role", "text", "at"}, flags: func(fs *flag.FlagSet) func(*verbCall) error {
			autonomous := fs.Bool("autonomous", false, "grant the agent its dangerous flags for this turn")
			limit := fs.Int("limit", 0, "transcript entries to show")
			return func(v *verbCall) error {
				if len(v.pos) == 1 {
					v.run = func(v *verbCall) int { return v.chatHistory(*limit) }
					return nil
				}
				v.run = func(v *verbCall) int { return v.chat(*autonomous) }
				return nil
			}
		}}}
}

// chatHistory prints the transcript, oldest first, from the agent's turns,
// which the server lists newest first. --limit keeps the last N entries.
func (v *verbCall) chatHistory(limit int) int {
	var list struct {
		Turns []struct {
			Request  string `json:"request"`
			Response string `json:"response"`
			Error    string `json:"error"`
			QueuedAt string `json:"queued_at"`
			EndedAt  string `json:"ended_at"`
		} `json:"turns"`
	}
	err := v.cl.JSON("GET", "/v1/sandboxes/"+url.PathEscape(v.pos[0])+"/agent/turns", nil, &list)
	var apiErr *APIError
	if errors.As(err, &apiErr) && slices.Contains([]string{"agent_unreachable", "agent_transport_unsupported", "agent_not_supported"}, apiErr.Code) {
		// ponytail: a sandbox with no agent supervisor keeps its transcript on the blocking call; drop at its 2027-08-10 sunset.
		raw, err := v.send("GET", withQuery(v.url(), "limit", limit), nil)
		if err != nil {
			return v.c.fail(err)
		}
		return v.respond(raw)
	}
	if err != nil {
		return v.c.fail(err)
	}
	messages := []map[string]string{}
	for _, turn := range slices.Backward(list.Turns) {
		messages = append(messages, map[string]string{"role": "user", "text": turn.Request, "at": turn.QueuedAt})
		if turn.EndedAt != "" {
			reply := cmp.Or(turn.Response, turn.Error, "(no reply)")
			messages = append(messages, map[string]string{"role": "agent", "text": reply, "at": turn.EndedAt})
		}
	}
	if limit > 0 && len(messages) > limit {
		messages = messages[len(messages)-limit:]
	}
	raw, err := json.Marshal(map[string]any{"messages": messages})
	if err != nil {
		return v.c.fail(err)
	}
	return v.respond(raw)
}

// chatStreamIdle is how long the event stream may stay silent before it counts
// as dropped; the server sends a keepalive every 25 seconds.
var chatStreamIdle = time.Minute

// chat submits the message as an agent turn and prints its reply as it streams.
// The turn runs on the workstation whatever happens to this connection.
func (v *verbCall) chat(autonomous bool) int {
	agent := "/v1/sandboxes/" + url.PathEscape(v.pos[0]) + "/agent"
	body := map[string]any{"message": v.pos[1], "mode": "guided"}
	if autonomous {
		body["mode"] = "autonomous"
	}
	var turn struct {
		ID  string `json:"turn_id"`
		Seq uint64 `json:"seq"`
	}
	// Submitting may first have to resume a paused workstation.
	slow(v.cl)
	var apiErr *APIError
	unreachable := func(err error) bool { return errors.As(err, &apiErr) && apiErr.Code == "agent_unreachable" }
	err := v.cl.JSON("POST", agent+"/turns", body, &turn)
	// A workstation just woken may still be starting its agent supervisor.
	for tries := 1; tries < 3 && unreachable(err); tries++ {
		time.Sleep(agentPollEvery)
		err = v.cl.JSON("POST", agent+"/turns", body, &turn)
	}
	if !autonomous && errors.As(err, &apiErr) && apiErr.Status == http.StatusConflict &&
		strings.Contains(apiErr.Msg, "cannot run in that mode") {
		// The agent has no approval gate, so without --autonomous it runs nothing
		// on its own, as the blocking chat call did.
		body["mode"] = "supervised"
		err = v.cl.JSON("POST", agent+"/turns", body, &turn)
	}
	if unreachable(err) || errors.As(err, &apiErr) && apiErr.Code == "agent_transport_unsupported" {
		// ponytail: a workstation with no agent supervisor answers only the blocking call; drop this at its 2027-08-10 sunset.
		v.method, v.rows, v.text = "POST", "", printField("reply")
		raw, err := v.send(v.method, v.url(), map[string]any{"message": v.pos[1], "autonomous": autonomous})
		if err != nil {
			return v.c.fail(err)
		}
		return v.respond(raw)
	}
	if err != nil {
		return v.c.fail(err)
	}
	if turn.ID == "" {
		return v.c.fail(errors.New("the server accepted the message but named no turn"))
	}
	return v.followTurn(agent, turn.ID, turn.Seq)
}

// journalEvent is the part of an agent event that chat reads. A keepalive is
// passed on with Type "keepalive" and no Seq.
type journalEvent struct {
	Seq     uint64 `json:"seq"`
	Type    string `json:"type"`
	TurnID  string `json:"turn_id"`
	Payload struct {
		Text     string `json:"text"`
		Stream   string `json:"stream"`
		Error    string `json:"error"`
		Note     string `json:"note"`
		ExitCode int    `json:"exit_code"`
	} `json:"payload"`
}

// followTurn prints one turn's reply from the event stream until the turn
// ends. A dropped stream resumes after the last event seen, so nothing is lost.
func (v *verbCall) followTurn(agent, turnID string, cursor uint64) int {
	c := v.c
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	later := fmt.Sprintf("turn %s keeps running; see its reply with: pilldrops agent turn %s %s", turnID, v.pos[0], turnID)
	var reply, errText strings.Builder
	noted := false

	finish := func(ev journalEvent) int {
		if ev.Type != "turn.finished" {
			detail := cmp.Or(ev.Payload.Error, ev.Payload.Note)
			if detail == "" && c.jsonOut {
				// Text mode has already shown it on stderr.
				detail = strings.TrimSpace(errText.String())
			}
			if detail == "" {
				detail = fmt.Sprintf("the agent exited with code %d", ev.Payload.ExitCode)
			}
			if !c.jsonOut && reply.Len() > 0 && !strings.HasSuffix(reply.String(), "\n") {
				fmt.Fprintln(c.stdout)
			}
			state := strings.TrimPrefix(ev.Type, "turn.")
			return c.fail(fmt.Errorf("turn %s %s: %s", turnID, state, detail))
		}
		text := reply.String()
		if strings.TrimSpace(text) == "" {
			text = "(the agent finished without printing anything)"
			if !c.jsonOut {
				fmt.Fprintln(c.stdout, text)
			}
		} else if !c.jsonOut && !strings.HasSuffix(text, "\n") {
			fmt.Fprintln(c.stdout)
		}
		if c.jsonOut {
			printJSON(c.stdout, map[string]any{"reply": text, "turn_id": turnID, "state": "done"})
		}
		return ExitOK
	}

	stopped := func(why string) int {
		if !c.jsonOut {
			fmt.Fprintln(c.stderr)
		}
		return c.fail(errors.New(why + ": " + later))
	}

	// watch reads one connection: ended is false when it dropped before the turn
	// did, and alive says the server kept it open with keepalives.
	watch := func(stream io.ReadCloser) (exit int, ended, alive bool) {
		events, done := make(chan journalEvent), make(chan struct{})
		defer func() { close(done); _ = stream.Close() }()
		go func() {
			defer close(events)
			in := bufio.NewScanner(stream)
			in.Buffer(make([]byte, 1<<20), 16<<20) // one event can carry a whole agent answer
			for in.Scan() {
				var ev journalEvent
				if data, ok := strings.CutPrefix(in.Text(), "data:"); ok {
					_ = json.Unmarshal([]byte(strings.TrimSpace(data)), &ev)
				} else if strings.HasPrefix(in.Text(), ":") {
					ev.Type = "keepalive"
				} else {
					continue
				}
				select {
				case events <- ev:
				case <-done:
					return
				}
			}
		}()
		idle := time.NewTimer(chatStreamIdle)
		defer idle.Stop()
		for {
			select {
			case <-ctx.Done():
				return stopped("stopped watching"), true, alive
			case <-idle.C:
				return 0, false, alive
			case ev, open := <-events:
				if !open {
					return 0, false, alive
				}
				idle.Reset(chatStreamIdle)
				alive = alive || ev.Type == "keepalive"
				if ev.Seq <= cursor {
					continue
				}
				cursor = ev.Seq
				if ev.TurnID != turnID {
					continue
				}
				switch ev.Type {
				case "turn.output":
					if ev.Payload.Stream == "stderr" {
						errText.WriteString(ev.Payload.Text)
						if !c.jsonOut && !c.quiet {
							fmt.Fprint(c.stderr, ev.Payload.Text)
						}
						continue
					}
					reply.WriteString(ev.Payload.Text)
					if !c.jsonOut {
						fmt.Fprint(c.stdout, ev.Payload.Text)
					}
				case "approval.requested":
					if !noted && !c.jsonOut && !c.quiet {
						fmt.Fprintf(c.stderr, "the agent is waiting on an approval: pilldrops agent approvals %s\n", v.pos[0])
						noted = true
					}
				case "turn.finished", "turn.failed", "turn.interrupted":
					return finish(ev), true, alive
				}
			}
		}
	}

	for stalls, first := 0, true; stalls < 5; first = false {
		if !first {
			select {
			case <-ctx.Done():
				return stopped("stopped watching")
			case <-time.After(agentPollEvery):
			}
		}
		start := cursor
		stream, err := v.cl.StreamContext(ctx, fmt.Sprintf("%s/events?since_seq=%d", agent, cursor))
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.Status < 500 && apiErr.Status != http.StatusTooManyRequests {
			return c.fail(err)
		}
		alive := false
		if err == nil {
			var exit int
			var ended bool
			if exit, ended, alive = watch(stream); ended {
				return exit
			}
		}
		// A connection held open for a long wait, an approval say, is not a stall.
		if alive || cursor != start {
			stalls = 0
		} else {
			stalls++
		}
	}
	return stopped("lost the event stream")
}

func chatLinkVerbs() []apiVerb {
	return []apiVerb{
		{args: "<id> [--read-only] [--autonomous]", method: "POST", path: "/v1/sandboxes/%s/chat-link", flags: func(fs *flag.FlagSet) func(*verbCall) error {
			readOnly := fs.Bool("read-only", false, "the link may report but never write or execute")
			autonomous := fs.Bool("autonomous", false, "grant the agent its dangerous flags on this link")
			return func(v *verbCall) error {
				v.body = map[string]any{"read_only": *readOnly, "autonomous": *autonomous}
				return nil
			}
		}},
		{sub: "rm", args: "<id> --confirm", method: "DELETE", path: "/v1/sandboxes/%s/chat-link", confirm: true},
	}
}

func channelVerbs() []apiVerb {
	return []apiVerb{{args: "<id>", method: "GET", path: "/v1/sandboxes/%s/channels", rows: "channels", envelope: true,
		cols: []string{"id", "name", "available", "linked", "reason"}}}
}

func auditVerbs() []apiVerb {
	return []apiVerb{{args: "[--limit N]", method: "GET", path: "/v1/audit", rows: "entries", cols: []string{"at", "action", "target", "key_id"},
		flags: func(fs *flag.FlagSet) func(*verbCall) error {
			limit := fs.Int("limit", 0, "entries to show")
			return func(v *verbCall) error {
				v.path = withQuery(v.path, "limit", *limit)
				return nil
			}
		}}}
}

const sandboxIntegrationsUsage = "usage: pilldrops sandbox integrations <id> [add|rm <server>... [--env K=V ...]]"

// sandboxIntegrations reads or edits one sandbox's MCP servers. The route only
// replaces the whole set, so add and rm read it first.
func sandboxIntegrations(c *cmdCtx, cl *Client, args []string) int {
	fs := flag.NewFlagSet("sandbox integrations", flag.ContinueOnError)
	fs.SetOutput(c.stderr)
	var envFlag stringList
	fs.Var(&envFlag, "env", "credential KEY=VAL, repeatable")
	pos, err := parseMixed(fs, args)
	if err != nil {
		fmt.Fprintln(c.stderr, sandboxIntegrationsUsage)
		return ExitUsage
	}
	pos = c.wantID("sandbox integrations", pos)
	if len(pos) == 0 || len(pos) == 2 || (len(pos) > 2 && pos[1] != "add" && pos[1] != "rm") {
		fmt.Fprintln(c.stderr, sandboxIntegrationsUsage)
		return ExitUsage
	}
	env, err := envMap(envFlag)
	if err != nil {
		fmt.Fprintf(c.stderr, "pilldrops sandbox integrations: %v\n", err)
		return ExitUsage
	}
	path := "/v1/sandboxes/" + url.PathEscape(pos[0]) + "/integrations"
	call := &verbCall{c: c, cl: cl, apiVerb: apiVerb{text: printField("servers")}}
	raw, err := call.send("GET", path, nil)
	if err != nil {
		return c.fail(err)
	}
	if len(pos) == 1 {
		return call.respond(raw)
	}
	var current struct {
		Servers []string `json:"servers"`
	}
	if err := json.Unmarshal(raw, &current); err != nil {
		return c.fail(fmt.Errorf("unreadable integrations: %w", err))
	}
	servers := []string{}
	for _, s := range current.Servers {
		if !slices.Contains(pos[2:], s) {
			servers = append(servers, s)
		}
	}
	if pos[1] == "add" {
		servers = append(servers, pos[2:]...)
	}
	body := map[string]any{"servers": servers}
	if env != nil {
		body["env"] = env
	}
	raw, err = call.send("POST", path, body)
	if err != nil {
		return c.fail(err)
	}
	return call.respond(raw)
}
