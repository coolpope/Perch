package app

import (
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"

	"github.com/marukolibro/Perch/internal/workspace"
	"github.com/marukolibro/Perch/locales"
)

// isHTMLPath reports whether target names an HTML file by extension.
func isHTMLPath(target string) bool {
	switch strings.ToLower(path.Ext(strings.ReplaceAll(target, `\`, "/"))) {
	case ".html", ".htm":
		return true
	default:
		return false
	}
}

// isHTML reports whether the document is an HTML file that can open in a browser.
func (d *document) isHTML() bool {
	return d != nil && isHTMLPath(d.path)
}

// openActiveInBrowser opens the active HTML document in the default web browser.
func (a *App) openActiveInBrowser() {
	d := a.activeDocument()
	if d == nil || !d.isHTML() {
		return
	}
	a.openDocumentInBrowser(d)
}

// openDocumentInBrowser saves unsaved edits on a workspace HTML document and
// opens its file in the system's default web browser.
func (a *App) openDocumentInBrowser(d *document) {
	if d == nil || !d.isHTML() {
		return
	}
	if !d.external && d.modified() {
		if err := a.save(d); err != nil {
			a.notice = saveFailure(d.name(), err)
			return
		}
	}
	absPath := d.absolutePath(a.root)
	if !d.external {
		entry, err := workspace.Stat(a.root, d.path)
		if err != nil {
			a.tell(openFailure(d.path, err))
			return
		}
		if entry.IsDir {
			return
		}
	} else {
		info, err := os.Stat(absPath)
		if err != nil {
			a.tell(openFailure(d.path, err))
			return
		}
		if info.IsDir() {
			return
		}
	}
	go a.launchInBrowser(absPath, d.name())
}

// openPathInBrowser opens a workspace HTML file in the default web browser,
// saving its open buffer first when it has unsaved edits.
func (a *App) openPathInBrowser(target string) {
	if target == "" || target == "." || !isHTMLPath(target) {
		return
	}
	for _, d := range a.documents {
		if !d.external && d.path == target {
			a.openDocumentInBrowser(d)
			return
		}
	}
	entry, err := workspace.Stat(a.root, target)
	if err != nil {
		a.tell(openFailure(target, err))
		return
	}
	if entry.IsDir {
		return
	}
	go a.launchInBrowser(a.fullPath(target), path.Base(target))
}

// launchInBrowser runs off the main thread so querying or launching the system
// browser never blocks the UI.
func (a *App) launchInBrowser(absPath string, name string) {
	if err := a.openInBrowser(absPath); err != nil {
		a.post(func() {
			a.tell(toast{title: locales.BrowserOpenFailed(name), detail: err.Error()})
		})
	}
}

// openFileInBrowser opens a local HTML file in the system's default web browser
// rather than the default .html file handler (which may be a code editor),
// falling back to Shell.OpenPath if the browser cannot be resolved or launched.
func openFileInBrowser(absPath string) error {
	if abs, err := filepath.Abs(absPath); err == nil {
		absPath = abs
	}
	if browser, err := mygo.Shell.DefaultApp("https://example.com"); err == nil {
		cmdName, args, wait := browserCommand(runtime.GOOS, browser, absPath, exec.LookPath)
		if cmdName != "" {
			cmd := exec.Command(cmdName, args...)
			if wait {
				if err := cmd.Run(); err == nil {
					return nil
				}
			} else if err := cmd.Start(); err == nil {
				go func() { _ = cmd.Wait() }()
				return nil
			}
		}
	}
	return mygo.Shell.OpenPath(absPath)
}

// browserCommand returns the platform command to open absPath directly in the
// resolved default web browser, or an empty name to fall back to Shell.OpenPath.
func browserCommand(goos string, browser mygo.InstalledApp, absPath string, lookPath func(string) (string, error)) (name string, args []string, wait bool) {
	switch goos {
	case "darwin":
		if browser.Path != "" {
			return "open", []string{"-a", browser.Path, absPath}, true
		}
	case "linux":
		targetURL := fileURLForOS(absPath, goos)
		if strings.HasSuffix(browser.Path, ".desktop") {
			if gio, err := lookPath("gio"); err == nil && gio != "" {
				return gio, []string{"launch", browser.Path, targetURL}, true
			}
		}
		if browser.ID != "" {
			if launcher, err := lookPath("gtk-launch"); err == nil && launcher != "" {
				return launcher, []string{browser.ID, targetURL}, true
			}
		}
	case "windows":
		lower := strings.ToLower(browser.Path)
		if strings.HasSuffix(lower, ".exe") && !strings.HasPrefix(lower, "shell:") {
			return browser.Path, []string{fileURLForOS(absPath, goos)}, false
		}
	}
	return "", nil, false
}

// fileURLForOS encodes a local absolute path as a file:// URL for goos.
func fileURLForOS(absPath string, goos string) string {
	slashed := absPath
	if goos == "windows" {
		slashed = strings.ReplaceAll(absPath, `\`, "/")
		if strings.HasPrefix(slashed, "//") {
			rest := strings.TrimPrefix(slashed, "//")
			host, p, _ := strings.Cut(rest, "/")
			return (&url.URL{Scheme: "file", Host: host, Path: "/" + p}).String()
		}
	}
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	return (&url.URL{Scheme: "file", Path: slashed}).String()
}
