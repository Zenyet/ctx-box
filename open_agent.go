package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"ctx-box/locales"
)

// terminalApp is one terminal the app can open, plus the name its macOS app
// answers to with `open -a` and its bundle ID for detection. The scriptable
// ones are special-cased.
type terminalApp struct {
	ID     string
	Name   string
	App    string
	Bundle string
}

// terminalApps are the terminals Settings can show when they are installed.
// IDs persist in settings.json; keep them stable.
var terminalApps = []terminalApp{
	{ID: "system", Name: "System default"},
	{ID: "terminal", Name: "Terminal", Bundle: "com.apple.Terminal"},
	{ID: "iterm2", Name: "iTerm2", Bundle: "com.googlecode.iterm2"},
	{ID: "warp", Name: "Warp", App: "Warp", Bundle: "dev.warp.Warp-Stable"},
	{ID: "ghostty", Name: "Ghostty", App: "Ghostty", Bundle: "com.mitchellh.ghostty"},
	{ID: "kitty", Name: "kitty", App: "kitty", Bundle: "net.kovidgoyal.kitty"},
	{ID: "alacritty", Name: "Alacritty", App: "Alacritty", Bundle: "org.alacritty"},
	{ID: "wezterm", Name: "WezTerm", App: "WezTerm", Bundle: "com.github.wez.wezterm"},
	{ID: "hyper", Name: "Hyper", App: "Hyper", Bundle: "co.zeit.hyper"},
}

// terminalName is the display name of a terminal ID, defaulting to the
// system terminal.
func terminalName(id string) string {
	for _, t := range terminalApps {
		if t.ID == id {
			return t.Name
		}
	}
	return locales.T("System default")
}

func terminalAppName(id string) string {
	for _, t := range terminalApps {
		if t.ID == id {
			return t.App
		}
	}
	return ""
}

// shellQuote single-quotes a path for a POSIX shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

// appleScriptEscape escapes a string for an AppleScript double-quoted
// literal.
func appleScriptEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

// openAgentInTerminal opens the chosen terminal in dir and runs cmd there,
// when cmd is non-empty. On macOS it drives the terminal selected in
// Settings; Linux uses x-terminal-emulator and Windows uses cmd.
func openAgentInTerminal(cmd, dir, terminalID string) error {
	shell := ""
	if dir != "" {
		shell = "cd " + shellQuote(dir)
	}
	if cmd != "" {
		if shell != "" {
			shell += " && "
		}
		shell += cmd
	}
	if shell == "" {
		return errors.New(locales.T("no project directory to open"))
	}

	switch runtime.GOOS {
	case "darwin":
		return openTerminalDarwin(shell, terminalID)
	case "linux":
		return runAndReport("x-terminal-emulator", "-e", "sh", "-c", shell)
	case "windows":
		return runAndReport("cmd", "/c", "start", "cmd", "/k", shell)
	}
	return errors.New(locales.T("no default terminal on this platform"))
}

// openTerminalDarwin runs shell in the chosen macOS terminal. Terminal and
// iTerm2 are scripted directly; the rest and the system default open a
// .command file, which macOS hands to their default shell.
func openTerminalDarwin(shell, id string) error {
	switch id {
	case "terminal":
		return runAndReport("osascript", "-e",
			`tell application "Terminal" to do script "`+appleScriptEscape(shell)+`"`)
	case "iterm2":
		script := "tell application \"iTerm2\"\n" +
			"create window with default profile\n" +
			"tell current session of current window\n" +
			"write text \"" + appleScriptEscape(shell) + "\"\n" +
			"end tell\n" +
			"end tell"
		return runAndReport("osascript", "-e", script)
	default:
		return openCommandFile(shell, terminalAppName(id))
	}
}

// openCommandFile writes the shell line to a .command file and opens it in
// app, or in the system's default handler when app is empty.
func openCommandFile(shell, app string) error {
	f, err := os.CreateTemp("", "ctx-box-*.command")
	if err != nil {
		return err
	}
	name := f.Name()
	if _, err := f.WriteString("#!/bin/sh\n" + shell + "\n"); err != nil {
		f.Close()
		os.Remove(name)
		return err
	}
	if err := f.Chmod(0o755); err != nil {
		f.Close()
		os.Remove(name)
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if app == "" {
		return runAndReport("open", name)
	}
	return runAndReport("open", "-a", app, name)
}

// runAndReport runs a command and returns its error, with the combined
// output appended when it fails, so launch failures reach the toast.
func runAndReport(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("%s: %s", err, msg)
		}
		return err
	}
	return nil
}
