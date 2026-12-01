package daemon

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"github.com/daffirds/agent-shift/internal/app"
)

// The daemon runs in the background as a launchd LaunchAgent: `agent-shift start` installs and
// loads it (so it also starts at every login), `agent-shift stop` unloads and removes it. It runs
// in the user's session, so the CLIs' own logins (Keychain, credential files) keep working.

const label = "com.github.daffirds.agent-shift"

// PlistPath is where the LaunchAgent lives.
func PlistPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", label+".plist")
}

// Installed reports whether the LaunchAgent is installed.
func Installed() bool {
	_, err := os.Stat(PlistPath())
	return err == nil
}

func domain() string { return "gui/" + strconv.Itoa(os.Getuid()) }

func xmlEscape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// install writes the LaunchAgent for exe and loads it, which starts the daemon. pathEnv is the
// PATH the daemon should see (launchd's own PATH is minimal and would hide the claude/codex CLIs).
func install(exe, pathEnv string) error {
	home, _ := os.UserHomeDir()
	logFile := filepath.Join(app.LogsDir(), "launchd.log")
	if err := os.MkdirAll(app.LogsDir(), 0o700); err != nil {
		return err
	}
	env := map[string]string{"PATH": pathEnv, "HOME": home, "USER": os.Getenv("USER"), "LANG": "en_US.UTF-8"}
	if h := os.Getenv(app.HomeEnv); h != "" {
		env[app.HomeEnv] = h
	}
	var envXML bytes.Buffer
	for k, v := range env {
		if v != "" {
			fmt.Fprintf(&envXML, "\t\t<key>%s</key>\n\t\t<string>%s</string>\n", xmlEscape(k), xmlEscape(v))
		}
	}
	// KeepAlive.SuccessfulExit=false: launchd restarts a crashed daemon but not one that exited
	// cleanly. ExitTimeOut leaves time for every session's CLI to shut down.
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>run</string>
		<string>--service</string>
	</array>
	<key>EnvironmentVariables</key>
	<dict>
%s	</dict>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<dict>
		<key>SuccessfulExit</key>
		<false/>
	</dict>
	<key>ThrottleInterval</key>
	<integer>30</integer>
	<key>ExitTimeOut</key>
	<integer>60</integer>
	<key>ProcessType</key>
	<string>Background</string>
	<key>StandardOutPath</key>
	<string>%s</string>
	<key>StandardErrorPath</key>
	<string>%s</string>
</dict>
</plist>
`, label, xmlEscape(exe), envXML.String(), xmlEscape(logFile), xmlEscape(logFile))
	path := PlistPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	_ = exec.Command("launchctl", "bootout", domain()+"/"+label).Run()
	if err := os.WriteFile(path, []byte(plist), 0o644); err != nil {
		return err
	}
	if out, err := exec.Command("launchctl", "bootstrap", domain(), path).CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl bootstrap: %v: %s", err, bytes.TrimSpace(out))
	}
	return nil
}

// uninstall unloads the LaunchAgent (launchd stops the daemon) and removes it.
func uninstall() error {
	_ = exec.Command("launchctl", "bootout", domain()+"/"+label).Run()
	if err := os.Remove(PlistPath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
