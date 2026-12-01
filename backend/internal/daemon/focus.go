package daemon

import (
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// NormalizeTTY converts a `ps` TTY value (e.g. "s002", "ttys003", or "/dev/ttys003") to "/dev/ttys003".
// Returns "" for detached/unknown TTYs like "??" or "-".
func NormalizeTTY(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "??" || s == "?" || s == "-" {
		return ""
	}
	if strings.HasPrefix(s, "/dev/") {
		return s
	}
	// macOS `ps aux` reports PTYs as "s002" (short for "ttys002").
	if len(s) >= 2 && s[0] == 's' && s[1] >= '0' && s[1] <= '9' {
		return "/dev/tty" + s
	}
	return "/dev/" + s
}

// resolveTTYForPID queries `ps` for the controlling TTY of pid when not provided by the caller.
func resolveTTYForPID(pid int) string {
	if pid <= 0 {
		return ""
	}
	out, err := exec.Command("ps", "-o", "tty=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return ""
	}
	return NormalizeTTY(string(out))
}

// appleScriptQuote safely quotes a string for AppleScript.
func appleScriptQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

func runAppleScript(script string) (string, error) {
	out, err := exec.Command("osascript", "-e", script).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// focusITerm2ByTTY activates the iTerm2 window/tab/session whose tty matches ttyPath.
func focusITerm2ByTTY(ttyPath string) bool {
	if ttyPath == "" {
		return false
	}
	script := fmt.Sprintf(`
if application "iTerm2" is running then
	tell application "iTerm2"
		repeat with w in windows
			repeat with t in tabs of w
				repeat with s in sessions of t
					if tty of s is %s then
						select t
						select w
						activate
						return "ok"
					end if
				end repeat
			end repeat
		end repeat
	end tell
end if
return "miss"
`, appleScriptQuote(ttyPath))
	out, err := runAppleScript(script)
	return err == nil && out == "ok"
}

// focusTerminalAppByTTY activates the macOS Terminal.app window/tab whose tty matches ttyPath.
func focusTerminalAppByTTY(ttyPath string) bool {
	if ttyPath == "" {
		return false
	}
	script := fmt.Sprintf(`
if application "Terminal" is running then
	tell application "Terminal"
		repeat with w in windows
			repeat with t in tabs of w
				if tty of t is %s then
					set selected tab of w to t
					set index of w to 1
					activate
					return "ok"
				end if
			end repeat
		end repeat
	end tell
end if
return "miss"
`, appleScriptQuote(ttyPath))
	out, err := runAppleScript(script)
	return err == nil && out == "ok"
}

// focusTmuxByTTY checks whether ttyPath belongs to a tmux pane; if so, selects that pane/window
// and then focuses the attached tmux client's terminal.
func focusTmuxByTTY(ttyPath string) bool {
	if ttyPath == "" {
		return false
	}
	tmuxBin, err := exec.LookPath("tmux")
	if err != nil {
		return false
	}
	out, err := exec.Command(tmuxBin, "list-panes", "-a", "-F", "#{pane_tty}\t#{session_name}:#{window_index}.#{pane_index}\t#{session_name}").Output()
	if err != nil {
		return false
	}
	var targetPane, sessionName string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.Split(line, "\t")
		if len(parts) >= 3 && strings.TrimSpace(parts[0]) == ttyPath {
			targetPane = strings.TrimSpace(parts[1])
			sessionName = strings.TrimSpace(parts[2])
			break
		}
	}
	if targetPane == "" {
		return false
	}
	_ = exec.Command(tmuxBin, "select-window", "-t", targetPane).Run()
	_ = exec.Command(tmuxBin, "select-pane", "-t", targetPane).Run()

	// Find an attached client for this session and focus its host terminal.
	clients, err := exec.Command(tmuxBin, "list-clients", "-t", sessionName, "-F", "#{client_tty}").Output()
	if err == nil {
		for _, c := range strings.Split(strings.TrimSpace(string(clients)), "\n") {
			cTTY := NormalizeTTY(c)
			if cTTY != "" {
				if focusITerm2ByTTY(cTTY) || focusTerminalAppByTTY(cTTY) {
					return true
				}
			}
		}
	}
	return true
}

// buildCursorDeeplink builds a cursor://file/<abs-path> URL for a directory.
func buildCursorDeeplink(cwd string) string {
	clean := filepath.Clean(strings.TrimSpace(cwd))
	if clean == "" || clean == "." {
		return ""
	}
	u := url.URL{Scheme: "cursor", Host: "file", Path: clean}
	return u.String()
}

// focusByCWD falls back to opening the workspace directory in Cursor (if installed) or Terminal.
func focusByCWD(cwd string) (string, error) {
	clean := strings.TrimSpace(cwd)
	if clean == "" {
		return "", errors.New("no tty or cwd available to focus")
	}
	if _, err := exec.Command("osascript", "-e", `id of application "Cursor"`).Output(); err == nil {
		if link := buildCursorDeeplink(clean); link != "" {
			if err := exec.Command("open", link).Run(); err == nil {
				return "cursor", nil
			}
		}
	}
	if err := exec.Command("open", "-a", "Terminal", clean).Run(); err == nil {
		return "terminal-cwd", nil
	}
	return "", fmt.Errorf("failed to focus cwd %q", clean)
}

// FocusAgent brings the terminal tab or editor hosting the given agent to the foreground.
// It tries iTerm2 by TTY, Terminal.app by TTY, tmux pane + attached terminal, and finally Cursor/Terminal by cwd.
func FocusAgent(pid int, tty, cwd string) (string, error) {
	ttyPath := NormalizeTTY(tty)
	if ttyPath == "" && pid > 0 {
		ttyPath = resolveTTYForPID(pid)
	}
	if ttyPath != "" {
		if focusITerm2ByTTY(ttyPath) {
			return "iterm2", nil
		}
		if focusTerminalAppByTTY(ttyPath) {
			return "terminal", nil
		}
		if focusTmuxByTTY(ttyPath) {
			return "tmux", nil
		}
	}
	if strings.TrimSpace(cwd) != "" {
		return focusByCWD(cwd)
	}
	if pid <= 0 && ttyPath == "" {
		return "", errors.New("pid, tty, or cwd is required")
	}
	return "", fmt.Errorf("no matching terminal window found for tty %q", ttyPath)
}
