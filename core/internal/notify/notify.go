// Package notify polls the atrium's activity feed from a paired device and
// delivers grouped desktop system notifications (docs/NOTIFICATIONS.md, step 5).
package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"styli/core/internal/activity"
	"styli/core/internal/atomicfile"
	"styli/core/internal/devicekey"
	"styli/core/internal/settings"
	"styli/core/internal/syncdev"
	"styli/core/internal/syncsrv"
)

// seenFile, in the config folder, holds the timestamp of the newest event shown.
const seenFile = "notify-seen"

// Kind describes an atrium activity kind, its notification title, plural text,
// and whether it is enabled by default.
type Kind struct {
	ID    string
	Title string
	Many  string
	On    bool
}

// Kinds matches the per-kind defaults in docs/NOTIFICATIONS.md (and Android/iOS).
var Kinds = []Kind{
	{ID: "conflict", Title: "Conflict", Many: "notes need settling", On: true},
	{ID: "failed", Title: "Failed change", Many: "changes failed", On: true},
	{ID: "rollback", Title: "Rollback", Many: "rollback events", On: true},
	{ID: "aiaddress", Title: "AI address changed", Many: "AI addresses changed", On: true},
	{ID: "device", Title: "Devices", Many: "device events", On: false},
	{ID: "ai", Title: "AI reading", Many: "readings finished", On: false},
	{ID: "zombie", Title: "Zombie files", Many: "deleted files came back", On: false},
	{ID: "maid", Title: "Cleanup", Many: "cleanup events", On: false},
}

// Group is one or more new events of the same kind.
type Group struct {
	Kind  string    `json:"kind"`
	Count int       `json:"count"`
	Text  string    `json:"text"`
	Time  time.Time `json:"time"`
}

// LookupKind returns the Kind for id, if known.
func LookupKind(id string) (Kind, bool) {
	for _, k := range Kinds {
		if k.ID == id {
			return k, true
		}
	}
	return Kind{}, false
}

// Format turns a Group into a notification title and body.
func Format(g Group) (title, body string, ok bool) {
	k, found := LookupKind(g.Kind)
	if !found {
		return "", "", false
	}
	if g.Count > 1 {
		return k.Title, fmt.Sprintf("%d %s. The newest: %s", g.Count, k.Many, g.Text), true
	}
	return k.Title, g.Text, true
}

// GroupEvents turns a newest-first activity feed into one Group per kind,
// ordered by each kind's oldest event.
func GroupEvents(events []activity.Event) []Group {
	out := []Group{}
	at := map[string]int{}
	for i := len(events) - 1; i >= 0; i-- {
		ev := events[i]
		j, ok := at[ev.Kind]
		if !ok {
			at[ev.Kind], j = len(out), len(out)
			out = append(out, Group{Kind: ev.Kind})
		}
		out[j].Count++
		out[j].Text, out[j].Time = ev.Text, ev.Time
	}
	return out
}

// Check asks the paired atrium for new activity since the last look, advances
// notify-seen, and returns the grouped events. On the very first look on a
// device it records "now" and returns no groups so old events never pop up.
// On an atrium (not paired as a device) it returns nil, false, nil.
func Check(ctx context.Context, vaultDir, configDir string) (groups []Group, offline bool, err error) {
	set, err := settings.Open(vaultDir, configDir)
	if err != nil {
		return nil, false, err
	}
	link := set.Device().Atrium
	if link == nil {
		return nil, false, nil
	}
	key, err := devicekey.Load(configDir)
	if err != nil {
		return nil, false, err
	}
	seenPath := filepath.Join(configDir, seenFile)
	seen := ""
	if b, err := os.ReadFile(seenPath); err == nil {
		seen = strings.TrimSpace(string(b))
	}
	callCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	b, err := syncdev.AtriumActivity(callCtx, syncsrv.ClientTLS(key, link.ID), append([]string{link.Addr}, link.Addrs...), seen)
	if errors.Is(err, syncdev.ErrUnreachable) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	var got struct{ Events []activity.Event }
	if err := json.Unmarshal(b, &got); err != nil {
		return nil, false, err
	}
	groups = GroupEvents(got.Events)
	if seen == "" {
		groups = nil
	}
	mark := time.Now().UTC().Format(time.RFC3339Nano)
	if len(got.Events) > 0 {
		mark = got.Events[0].Time.UTC().Format(time.RFC3339Nano)
	}
	if len(got.Events) > 0 || seen == "" {
		if _, err := atomicfile.Write(seenPath, strings.NewReader(mark), true); err != nil {
			return nil, false, err
		}
	}
	return groups, false, nil
}

// SendFunc delivers one desktop notification. Tests may replace Send.
var Send = sendDesktop

// CheckAndSend polls the atrium and delivers a desktop notification for each
// new group whose kind is enabled by default.
func CheckAndSend(ctx context.Context, vaultDir, configDir string) error {
	groups, offline, err := Check(ctx, vaultDir, configDir)
	if err != nil || offline {
		return err
	}
	for _, g := range groups {
		k, ok := LookupKind(g.Kind)
		if !ok || !k.On {
			continue
		}
		if title, body, ok := Format(g); ok {
			_ = Send(title, body)
		}
	}
	return nil
}

func sendDesktop(title, body string) error {
	cmd := desktopCmd(runtime.GOOS, title, body)
	if cmd == nil {
		return nil
	}
	return cmd.Run()
}

// desktopCmd builds the command that shows one notification, or nil when this
// system has no notifier. Note names reach title and body, so they must never
// be read as code or markup.
func desktopCmd(goos, title, body string) *exec.Cmd {
	switch goos {
	case "linux":
		bin, err := lookPath("notify-send")
		if err != nil {
			return nil // no notification daemon CLI installed
		}
		// Many daemons read the body as markup, so a name with < or & would
		// add markup or vanish.
		return exec.Command(bin, "--app-name=Styli", "--", title, html.EscapeString(body))
	case "darwin":
		bin, err := lookPath("osascript")
		if err != nil {
			return nil
		}
		esc := func(s string) string {
			s = strings.ReplaceAll(s, `\`, `\\`)
			return strings.ReplaceAll(s, `"`, `\"`)
		}
		script := fmt.Sprintf(`display notification "%s" with title "Styli — %s"`, esc(body), esc(title))
		return exec.Command(bin, "-e", script)
	case "windows":
		bin, err := lookPath("powershell")
		if err != nil {
			return nil
		}
		// The script is fixed and reads the text from environment variables,
		// so nothing in a note name is ever parsed as PowerShell. (Quoting
		// isn't enough: PowerShell also ends strings at curly quotes.)
		cmd := exec.Command(bin, "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", windowsScript)
		cmd.Env = append(os.Environ(), "STYLI_NOTIFY_TITLE=Styli — "+title, "STYLI_NOTIFY_BODY="+body)
		return cmd
	default:
		return nil
	}
}

// lookPath finds a notifier program; tests replace it.
var lookPath = exec.LookPath

// windowsScript is a Windows Forms balloon tip that needs no extra modules.
const windowsScript = `Add-Type -AssemblyName System.Windows.Forms; $n = New-Object System.Windows.Forms.NotifyIcon; $n.Icon = [System.Drawing.SystemIcons]::Information; $n.Visible = $true; $n.ShowBalloonTip(5000, $env:STYLI_NOTIFY_TITLE, $env:STYLI_NOTIFY_BODY, [System.Windows.Forms.ToolTipIcon]::Info)`
