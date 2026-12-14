package mcp

import (
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The Android tools let an agent see and drive the emulator in an Android
// sandbox. Every command runs through the exec API with adb; files go through
// the files API, whose relative paths start in the emulator user's home, where
// the sandbox's Android helper keeps pilldrops/status.json and watches apks/.
// Maintained here and copied to the CLI's pkg/mcp, like platformtools.go.

// notBooted is the exit code the scripts below use while Android is still booting.
const notBooted = 3

const bootCheck = `[ "$(adb shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = 1 ] || exit 3; `

// androidKeys are the key names android_act accepts, as Android keycodes.
var androidKeys = map[string]int{
	"home": 3, "back": 4, "call": 5, "volume_up": 24, "volume_down": 25, "power": 26,
	"tab": 61, "enter": 66, "delete": 67, "menu": 82, "search": 84, "recents": 187,
}

// shQuote single-quotes s for a POSIX shell.
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// androidExec runs script in the sandbox and returns its stdout, or the text
// of a tool error. A script that exits notBooted reads as "still booting".
func androidExec(a map[string]any, be Backend, script string, timeout int) (string, string) {
	body, _ := json.Marshal(map[string]any{"cmd": script, "timeout": timeout})
	resp, errText := apiCall(be, "POST", sbPath(a, "/exec"), body, "application/json")
	if errText != "" {
		return "", errText
	}
	var out struct {
		Stdout   string `json:"stdout"`
		Stderr   string `json:"stderr"`
		ExitCode int    `json:"exit_code"`
	}
	_ = json.Unmarshal(resp, &out)
	switch {
	case out.ExitCode == notBooted:
		return "", "Android is still booting: a first boot takes a few minutes, a resumed one under one. Try again shortly."
	case out.ExitCode != 0:
		return "", fmt.Sprintf("adb failed (exit %d): %s%s — is this an Android sandbox (template android, android-headless or mobile-test)?",
			out.ExitCode, out.Stderr, out.Stdout)
	}
	return out.Stdout, ""
}

// uiNode is one element of a uiautomator dump.
type uiNode struct {
	Text      string   `xml:"text,attr"`
	Desc      string   `xml:"content-desc,attr"`
	ID        string   `xml:"resource-id,attr"`
	Class     string   `xml:"class,attr"`
	Clickable bool     `xml:"clickable,attr"`
	Bounds    string   `xml:"bounds,attr"`
	Children  []uiNode `xml:"node"`
}

var (
	boundsRe     = regexp.MustCompile(`^\[(\d+),(\d+)\]\[(\d+),(\d+)\]$`)
	packageRe    = regexp.MustCompile(`^[A-Za-z0-9_.]+$`)
	unsafeNameRe = regexp.MustCompile(`[^A-Za-z0-9._-]`)
)

// installPoll is how often android_install looks for the helper's verdict; a var for tests.
var installPoll = 5 * time.Second

// maxUIElements caps the element list; a long scrolling list is summarised by its first screenful.
const maxUIElements = 150

// uiElements turns a uiautomator dump into one line per element worth naming:
// its label, kind and centre, which is what android_act's tap takes.
func uiElements(dump []byte) []string {
	var root uiNode
	if err := xml.Unmarshal(dump, &root); err != nil {
		return nil
	}
	var out []string
	var walk func(n uiNode)
	walk = func(n uiNode) {
		if len(out) >= maxUIElements {
			return
		}
		m := boundsRe.FindStringSubmatch(n.Bounds)
		label := strings.TrimSpace(n.Text)
		if label == "" {
			label = strings.TrimSpace(n.Desc)
		}
		if m != nil && (label != "" || n.Clickable) {
			x1, _ := strconv.Atoi(m[1])
			y1, _ := strconv.Atoi(m[2])
			x2, _ := strconv.Atoi(m[3])
			y2, _ := strconv.Atoi(m[4])
			line := fmt.Sprintf("%q %s", label, n.Class[strings.LastIndex(n.Class, ".")+1:])
			if n.Clickable {
				line += " clickable"
			}
			if id := n.ID[strings.LastIndex(n.ID, "/")+1:]; id != "" {
				line += " id=" + id
			}
			out = append(out, fmt.Sprintf("%s at (%d,%d)", line, (x1+x2)/2, (y1+y2)/2))
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return out
}

// apkName is the file name an APK downloaded from raw is saved under in apks/.
func apkName(raw string) string {
	u, err := url.Parse(raw)
	name := "app.apk"
	if err == nil {
		if base := path.Base(u.Path); base != "." && base != "/" {
			name = base
		}
	}
	name = unsafeNameRe.ReplaceAllString(name, "_")
	if !strings.HasSuffix(strings.ToLower(name), ".apk") {
		name += ".apk"
	}
	return name
}

func androidTools() []tool {
	return []tool{
		{
			name: "android_screen",
			desc: "See the phone in an Android sandbox: a screenshot plus a list of the elements on screen, " +
				"each with its label and the (x,y) to pass to android_act tap. Call it before acting and after, to check the result.",
			schema: obj(map[string]any{"sandbox_id": prop("string", "sandbox id")}, "sandbox_id"),
			run: func(a map[string]any, be Backend) map[string]any {
				_, errText := androidExec(a, be, bootCheck+"mkdir -p pilldrops && "+
					"adb exec-out screencap -p > pilldrops/screen.png && "+
					"adb shell uiautomator dump /sdcard/pd-ui.xml >/dev/null && adb exec-out cat /sdcard/pd-ui.xml > pilldrops/ui.xml", 60)
				if errText != "" {
					return toolError(errText)
				}
				png, errText := apiCall(be, "GET", sbPath(a, "/files?path="+url.QueryEscape("pilldrops/screen.png")), nil, "")
				if errText != "" {
					return toolError(errText)
				}
				// The element list is a help, not the answer: a screen uiautomator
				// cannot read (a game, a video) still has its screenshot.
				dump, _ := apiCall(be, "GET", sbPath(a, "/files?path="+url.QueryEscape("pilldrops/ui.xml")), nil, "")
				elems := uiElements(dump)
				text := "Elements on screen (label, kind, centre):\n" + strings.Join(elems, "\n")
				if len(elems) == 0 {
					text = "No labelled elements could be read from this screen; use the screenshot."
				}
				return map[string]any{"content": []map[string]any{
					{"type": "image", "data": base64.StdEncoding.EncodeToString(png), "mimeType": "image/png"},
					{"type": "text", "text": text},
				}}
			},
		},
		{
			name: "android_act",
			desc: "Do one thing on the phone in an Android sandbox: tap (x,y), swipe (x,y → x2,y2), type text into the focused field, " +
				"press a key (home, back, enter, delete, recents, …) or open an installed app by package. Coordinates are screen pixels, as android_screen reports them.",
			schema: obj(map[string]any{
				"sandbox_id":  prop("string", "sandbox id"),
				"action":      map[string]any{"type": "string", "enum": []string{"tap", "swipe", "type", "key", "open"}, "description": "what to do"},
				"x":           prop("integer", "tap or swipe start x"),
				"y":           prop("integer", "tap or swipe start y"),
				"x2":          prop("integer", "swipe end x"),
				"y2":          prop("integer", "swipe end y"),
				"duration_ms": prop("integer", "swipe duration (default 300)"),
				"text":        prop("string", "text to type"),
				"key":         prop("string", "key name: home, back, enter, delete, tab, recents, menu, search, power, volume_up, volume_down, call"),
				"package":     prop("string", "app package to open, e.g. com.android.settings"),
			}, "sandbox_id", "action"),
			run: func(a map[string]any, be Backend) map[string]any {
				var device string
				switch str(a, "action") {
				case "tap":
					device = fmt.Sprintf("input tap %d %d", num(a, "x"), num(a, "y"))
				case "swipe":
					ms := num(a, "duration_ms")
					if ms <= 0 {
						ms = 300
					}
					device = fmt.Sprintf("input swipe %d %d %d %d %d", num(a, "x"), num(a, "y"), num(a, "x2"), num(a, "y2"), ms)
				case "type":
					if str(a, "text") == "" {
						return toolError("type needs text")
					}
					// input text ends a word at a space, so spaces travel as %s.
					device = "input text " + shQuote(strings.ReplaceAll(str(a, "text"), " ", "%s"))
				case "key":
					code, ok := androidKeys[strings.ToLower(str(a, "key"))]
					if !ok {
						return toolError("unknown key " + shQuote(str(a, "key")) + "; use one of home, back, enter, delete, tab, recents, menu, search, power, volume_up, volume_down, call")
					}
					device = fmt.Sprintf("input keyevent %d", code)
				case "open":
					if !packageRe.MatchString(str(a, "package")) {
						return toolError("open needs a package name such as com.android.settings")
					}
					device = "monkey -p " + str(a, "package") + " -c android.intent.category.LAUNCHER 1"
				default:
					return toolError("action must be tap, swipe, type, key or open")
				}
				if _, errText := androidExec(a, be, bootCheck+"adb shell "+shQuote(device)+" >/dev/null", 60); errText != "" {
					return toolError(errText)
				}
				done, _ := json.Marshal(map[string]string{"done": str(a, "action"), "next": "android_screen shows the result"})
				return toolText(done)
			},
		},
		{
			name: "android_install",
			desc: "Install an APK from a URL in an Android sandbox: it is downloaded into apks/, installed and opened once the phone is ready, " +
				"and the result is returned (logs: read_file pilldrops/logcat.txt or pilldrops/crashes.txt). " +
				"To install a local file instead, write it to apks/<name>.apk and read pilldrops/status.json.",
			schema: obj(map[string]any{
				"sandbox_id": prop("string", "sandbox id"),
				"url":        prop("string", "http(s) URL of the APK"),
			}, "sandbox_id", "url"),
			run: func(a map[string]any, be Backend) map[string]any {
				raw := str(a, "url")
				if u, err := url.Parse(raw); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
					return toolError("url must be an http(s) URL of an APK")
				}
				name := apkName(raw)
				// Fetched beside apks/ and moved in whole, so the helper never sees half a file.
				script := "mkdir -p apks pilldrops && python3 -c " +
					shQuote("import sys, urllib.request; urllib.request.urlretrieve(sys.argv[1], sys.argv[2])") + " " +
					shQuote(raw) + " pilldrops/.download.apk && mv -f pilldrops/.download.apk apks/" + name
				if _, errText := androidExec(a, be, script, 180); errText != "" {
					return toolError("download failed: " + errText)
				}
				// Bounded so download plus wait stay under the 60 s an HTTP hop in front of the API may allow.
				var last []byte
				for range 6 {
					time.Sleep(installPoll)
					last, _ = apiCall(be, "GET", sbPath(a, "/files?path="+url.QueryEscape("pilldrops/status.json")), nil, "")
					var st struct {
						State string `json:"state"`
						Apps  []struct {
							File, State string
						} `json:"apps"`
					}
					_ = json.Unmarshal(last, &st)
					for _, app := range st.Apps {
						if app.File == name && (app.State == "installed" || app.State == "failed") {
							return toolText(last)
						}
					}
				}
				return toolText([]byte(fmt.Sprintf(`{"file":%q,"state":"pending","note":"downloaded; it installs as soon as Android has booted. read_file pilldrops/status.json for the result.","status":%s}`,
					name, orNull(last))))
			},
		},
	}
}

// orNull is raw when it is JSON, else null, for embedding in a JSON reply.
func orNull(raw []byte) string {
	if json.Valid(raw) {
		return string(raw)
	}
	return "null"
}
