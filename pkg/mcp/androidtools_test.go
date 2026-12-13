package mcp

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

// fakeAndroid answers exec with exitCode and the files API from files, and
// records every exec command.
type fakeAndroid struct {
	exitCode int
	files    map[string]string
	cmds     []string
}

func (f *fakeAndroid) backend(method, p string, body []byte, _ string) (int, []byte, error) {
	switch {
	case strings.HasSuffix(p, "/exec"):
		var req struct {
			Cmd string `json:"cmd"`
		}
		_ = json.Unmarshal(body, &req)
		f.cmds = append(f.cmds, req.Cmd)
		out, _ := json.Marshal(map[string]any{"stdout": "", "stderr": "", "exit_code": f.exitCode})
		return 200, out, nil
	case strings.Contains(p, "/files?path="):
		u, _ := url.Parse(p)
		if c, ok := f.files[u.Query().Get("path")]; ok {
			return 200, []byte(c), nil
		}
		return 404, []byte(`{"error":"not found"}`), nil
	}
	return 404, nil, nil
}

// An agent gets the screen as an image and the elements it can tap by centre,
// in one call.
func TestAndroidScreenReturnsTheImageAndTappableElements(t *testing.T) {
	f := &fakeAndroid{files: map[string]string{
		"pilldrops/screen.png": "\x89PNG-bytes",
		"pilldrops/ui.xml": `<?xml version="1.0"?><hierarchy rotation="0"><node class="android.widget.FrameLayout" bounds="[0,0][720,1520]">` +
			`<node text="Sign in" resource-id="com.example:id/login" class="android.widget.Button" clickable="true" bounds="[200,1100][520,1300]"/>` +
			`<node text="" class="android.view.View" clickable="false" bounds="[0,0][10,10]"/></node></hierarchy>`,
	}}
	res := callTool("android_screen", map[string]any{"sandbox_id": "sb-1"}, f.backend)
	if res["isError"] == true {
		t.Fatalf("error: %s", resultText(res))
	}
	content := res["content"].([]map[string]any)
	if content[0]["type"] != "image" || content[0]["data"] != base64.StdEncoding.EncodeToString([]byte("\x89PNG-bytes")) {
		t.Fatalf("first content %v, want the screenshot as a PNG image", content[0])
	}
	text := resultText(res)
	if !strings.Contains(text, `"Sign in" Button clickable id=login at (360,1200)`) {
		t.Errorf("elements %q, want the Sign in button with its centre", text)
	}
	if strings.Contains(text, "View") {
		t.Errorf("an unlabelled, unclickable view was listed: %q", text)
	}
}

func TestAndroidToolsSayWhenThePhoneIsStillBooting(t *testing.T) {
	f := &fakeAndroid{exitCode: notBooted}
	res := callTool("android_act", map[string]any{"sandbox_id": "sb-1", "action": "tap", "x": 1, "y": 2}, f.backend)
	if res["isError"] != true || !strings.Contains(resultText(res), "still booting") {
		t.Fatalf("result %v, want an error saying Android is still booting", res)
	}
}

// Typed text reaches the device as one argument, whatever quotes or spaces it
// holds; a key or package outside what is allowed never reaches a shell.
func TestAndroidActQuotesWhatItSends(t *testing.T) {
	f := &fakeAndroid{}
	res := callTool("android_act", map[string]any{"sandbox_id": "sb-1", "action": "type", "text": "it's me; rm -rf /"}, f.backend)
	if res["isError"] == true {
		t.Fatalf("error: %s", resultText(res))
	}
	want := `adb shell 'input text '\''it'\''\'\'''\''s%sme;%srm%s-rf%s/'\''' >/dev/null`
	if got := f.cmds[0]; !strings.HasSuffix(got, want) {
		t.Errorf("command\n%s\nwant suffix\n%s", got, want)
	}
	for _, args := range []map[string]any{
		{"action": "key", "key": "reboot"},
		{"action": "open", "package": "x; reboot"},
		{"action": "type"},
		{"action": "jump"},
	} {
		args["sandbox_id"] = "sb-1"
		if res := callTool("android_act", args, f.backend); res["isError"] != true {
			t.Errorf("%v accepted", args)
		}
	}
	if len(f.cmds) != 1 {
		t.Errorf("refused actions still ran %d commands", len(f.cmds)-1)
	}
}

// A URL is fetched next to apks/ and moved in whole, and the helper's verdict
// for that file is the answer.
func TestAndroidInstallWaitsForTheHelpersVerdict(t *testing.T) {
	installPoll = 0
	t.Cleanup(func() { installPoll = 5e9 })
	f := &fakeAndroid{files: map[string]string{
		"pilldrops/status.json": `{"state":"ready","apps":[{"file":"app-release.apk","package":"com.example","state":"installed","error":""}]}`,
	}}
	res := callTool("android_install", map[string]any{"sandbox_id": "sb-1", "url": "https://example.com/builds/app-release.apk?sig=x"}, f.backend)
	if res["isError"] == true {
		t.Fatalf("error: %s", resultText(res))
	}
	if !strings.Contains(resultText(res), `"state":"installed"`) {
		t.Errorf("result %s, want the installed verdict", resultText(res))
	}
	if cmd := f.cmds[0]; !strings.Contains(cmd, "'https://example.com/builds/app-release.apk?sig=x' pilldrops/.download.apk && mv -f pilldrops/.download.apk apks/app-release.apk") {
		t.Errorf("download command %q", cmd)
	}
	if res := callTool("android_install", map[string]any{"sandbox_id": "sb-1", "url": "file:///etc/passwd"}, f.backend); res["isError"] != true {
		t.Error("a non-http URL was accepted")
	}
}
