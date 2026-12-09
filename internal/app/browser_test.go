package app

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/marukolibro/Perch/locales"
)

func TestIsHTMLPath(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"index.html", true},
		{"docs/report.htm", true},
		{"PAGE.HTML", true},
		{"C:\\site\\Home.HTM", true},
		{"README.md", false},
		{"logo.svg", false},
		{"main.go", false},
		{"html", false},
		{"index.html.bak", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := isHTMLPath(tc.path); got != tc.want {
			t.Errorf("isHTMLPath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestFileURLForOS(t *testing.T) {
	if got, want := fileURLForOS("/Users/ada/my page #1%.html", "darwin"), "file:///Users/ada/my%20page%20%231%25.html"; got != want {
		t.Errorf("darwin file URL = %q, want %q", got, want)
	}
	if got, want := fileURLForOS(`C:\Users\ada\my page #1.html`, "windows"), "file:///C:/Users/ada/my%20page%20%231.html"; got != want {
		t.Errorf("windows file URL = %q, want %q", got, want)
	}
	if got, want := fileURLForOS(`\\fileserver\docs\index.html`, "windows"), "file://fileserver/docs/index.html"; got != want {
		t.Errorf("windows UNC file URL = %q, want %q", got, want)
	}
}

func TestBrowserCommand(t *testing.T) {
	noLookup := func(string) (string, error) { return "", errors.New("not found") }

	name, args, wait := browserCommand("darwin", mygo.InstalledApp{Path: "/Applications/Google Chrome.app"}, "/tmp/a.html", noLookup)
	if name != "open" || !slices.Equal(args, []string{"-a", "/Applications/Google Chrome.app", "/tmp/a.html"}) || !wait {
		t.Fatalf("darwin = (%q, %q, %v)", name, args, wait)
	}
	if name, _, _ := browserCommand("darwin", mygo.InstalledApp{}, "/tmp/a.html", noLookup); name != "" {
		t.Fatalf("darwin empty browser = %q, want fallback", name)
	}

	hasGio := func(bin string) (string, error) {
		if bin == "gio" {
			return "/usr/bin/gio", nil
		}
		return "", errors.New("not found")
	}
	name, args, wait = browserCommand("linux", mygo.InstalledApp{ID: "firefox.desktop", Path: "/usr/share/applications/firefox.desktop"}, "/tmp/a b.html", hasGio)
	if name != "/usr/bin/gio" || !slices.Equal(args, []string{"launch", "/usr/share/applications/firefox.desktop", "file:///tmp/a%20b.html"}) || !wait {
		t.Fatalf("linux gio = (%q, %q, %v)", name, args, wait)
	}

	hasGtk := func(bin string) (string, error) {
		if bin == "gtk-launch" {
			return "/usr/bin/gtk-launch", nil
		}
		return "", errors.New("not found")
	}
	name, args, wait = browserCommand("linux", mygo.InstalledApp{ID: "firefox.desktop", Path: "/usr/share/applications/firefox.desktop"}, "/tmp/a.html", hasGtk)
	if name != "/usr/bin/gtk-launch" || !slices.Equal(args, []string{"firefox.desktop", "file:///tmp/a.html"}) || !wait {
		t.Fatalf("linux gtk-launch = (%q, %q, %v)", name, args, wait)
	}

	name, args, wait = browserCommand("windows", mygo.InstalledApp{Path: `C:\Program Files\Chrome\chrome.exe`}, `C:\site\index.html`, noLookup)
	if name != `C:\Program Files\Chrome\chrome.exe` || !slices.Equal(args, []string{"file:///C:/site/index.html"}) || wait {
		t.Fatalf("windows exe = (%q, %q, %v)", name, args, wait)
	}
	if name, _, _ := browserCommand("windows", mygo.InstalledApp{Path: `shell:AppsFolder\Microsoft.Edge`}, `C:\site\index.html`, noLookup); name != "" {
		t.Fatalf("windows AUMID = %q, want fallback", name)
	}
}

func waitForBrowserOpen(t *testing.T, ch <-chan string) string {
	t.Helper()
	select {
	case got := <-ch:
		return got
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for openInBrowser")
		return ""
	}
}

func TestHTMLBrowserButtonAndAutoSave(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "main.go", "package main\n")
	writeFile(t, root, "index.html", "<h1>Old</h1>\n")

	a, tester := openWorkspace(t, root)
	opened := make(chan string, 4)
	a.openInBrowser = func(p string) error {
		opened <- p
		return nil
	}

	a.openFile("main.go")
	tester.Frame()
	if _, visible := tester.AccessByRole(ui.RoleButton, locales.OpenInBrowser()); visible {
		t.Fatal("Open in Browser button should not show for Go files")
	}

	a.openFile("index.html")
	tester.Frame()
	d := a.activeDocument()
	if d == nil || !d.isHTML() {
		t.Fatalf("active doc = %+v, want HTML", d)
	}
	if _, visible := tester.AccessByRole(ui.RoleButton, locales.OpenInBrowser()); !visible {
		t.Fatalf("Open in Browser button missing for HTML file; texts %q", tester.Texts())
	}

	// Unsaved edits should be saved automatically before launching the browser.
	d.editor.Buffer.Edit(editor.Edit{Start: 0, End: d.editor.Buffer.Len(), Text: "<h1>New</h1>\n"})
	if !d.modified() {
		t.Fatal("expected modified buffer before clicking Open in Browser")
	}
	if err := tester.Click(locales.OpenInBrowser()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()

	gotPath := waitForBrowserOpen(t, opened)
	wantPath := filepath.Join(a.root, "index.html")
	if gotPath != wantPath {
		t.Fatalf("opened path = %q, want %q", gotPath, wantPath)
	}
	if d.modified() {
		t.Fatal("document should be saved after opening in browser")
	}
	data, err := os.ReadFile(wantPath)
	if err != nil || string(data) != "<h1>New</h1>\n" {
		t.Fatalf("saved disk content = %q, err = %v", string(data), err)
	}
}

func TestHTMLBrowserDoesNotOverwriteConflict(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "index.html", "<h1>Disk</h1>\n")

	a, tester := openWorkspace(t, root)
	opened := make(chan string, 1)
	a.openInBrowser = func(p string) error {
		opened <- p
		return nil
	}

	a.openFile("index.html")
	tester.Frame()
	d := a.activeDocument()
	d.editor.Buffer.Edit(editor.Edit{Start: 0, End: d.editor.Buffer.Len(), Text: "<h1>Mine</h1>\n"})
	d.conflict = conflictChanged

	a.openActiveInBrowser()
	select {
	case p := <-opened:
		t.Fatalf("should not launch browser while conflict is unresolved, got %q", p)
	case <-time.After(50 * time.Millisecond):
	}
	if a.notice.title == "" {
		t.Fatal("expected save failure notice on conflict")
	}
}

func TestHTMLBrowserFileTreeAndExternalAndError(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "main.go", "package main\n")
	writeFile(t, root, "page.htm", "<p>hello</p>\n")

	a, tester := openWorkspace(t, root)
	opened := make(chan string, 4)
	a.openInBrowser = func(p string) error {
		opened <- p
		return nil
	}
	tester.Frame()

	// Non-HTML file should not show Open in Browser in the file tree context menu.
	if err := tester.RightClick("main.go"); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(tester.Menu(), locales.OpenInBrowser()) {
		t.Fatalf("Go file menu should not include Open in Browser: %q", tester.Menu())
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()

	// HTML file in file tree opens directly without opening a tab first.
	if err := tester.RightClick("page.htm"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(tester.Menu(), locales.OpenInBrowser()) {
		t.Fatalf("HTML file menu missing Open in Browser: %q", tester.Menu())
	}
	if err := tester.ChooseMenuItem(locales.OpenInBrowser()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if got, want := waitForBrowserOpen(t, opened), filepath.Join(a.root, "page.htm"); got != want {
		t.Fatalf("tree open = %q, want %q", got, want)
	}
	if len(a.documents) != 0 {
		t.Fatalf("file tree Open in Browser should not open a tab; got %d tabs", len(a.documents))
	}

	// If the HTML file is already open with unsaved edits, triggering from the tree saves it first.
	a.openFile("page.htm")
	tester.Frame()
	d := a.activeDocument()
	d.editor.Buffer.Edit(editor.Edit{Start: 0, End: d.editor.Buffer.Len(), Text: "<p>updated</p>\n"})
	a.openPathInBrowser("page.htm")
	if got, want := waitForBrowserOpen(t, opened), filepath.Join(a.root, "page.htm"); got != want {
		t.Fatalf("openPathInBrowser = %q, want %q", got, want)
	}
	if d.modified() {
		t.Fatal("openPathInBrowser should save open buffer first")
	}

	// Tab context menu offers Open in Browser for HTML tabs, and omits it for Go tabs.
	a.openFile("main.go")
	tester.Frame()
	if err := tester.RightClick(locales.ClosePath("main.go")); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(tester.Menu(), locales.CloseTab()) {
		t.Fatalf("expected Go tab menu, got %q", tester.Menu())
	}
	if slices.Contains(tester.Menu(), locales.OpenInBrowser()) {
		t.Fatalf("Go tab menu should not include Open in Browser: %q", tester.Menu())
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	a.chooseTab(0)
	tester.Frame()
	if err := tester.RightClick(locales.ClosePath("page.htm")); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(tester.Menu(), locales.OpenInBrowser()) {
		t.Fatalf("HTML tab menu missing Open in Browser: %q", tester.Menu())
	}
	if err := tester.ChooseMenuItem(locales.OpenInBrowser()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if got, want := waitForBrowserOpen(t, opened), filepath.Join(a.root, "page.htm"); got != want {
		t.Fatalf("tab menu open = %q, want %q", got, want)
	}

	// External read-only HTML files are also supported.
	extDir := t.TempDir()
	extPath := filepath.Join(extDir, "preview.html")
	if err := os.WriteFile(extPath, []byte("<p>ext</p>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.openExternalFile(extPath)
	tester.Frame()
	a.openActiveInBrowser()
	if got := waitForBrowserOpen(t, opened); got != extPath {
		t.Fatalf("external HTML open = %q, want %q", got, extPath)
	}

	// Browser launch failure reports a toast back on the main thread.
	posted := make(chan func(), 4)
	a.post = func(fn func()) { posted <- fn }
	a.openInBrowser = func(string) error { return errors.New("browser unavailable") }
	a.openActiveInBrowser()
	select {
	case fn := <-posted:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for error toast callback")
	}
	if a.brief.title != locales.BrowserOpenFailed("preview.html") || a.brief.detail != "browser unavailable" {
		t.Fatalf("error toast = %+v", a.brief)
	}
}

func TestOpenInBrowserMenuItemRegistered(t *testing.T) {
	d := NewDesktop()
	viewMenu := d.menu().Items()[5].Submenu
	found := false
	for _, item := range viewMenu {
		if item.Label == locales.OpenInBrowser() {
			found = true
			if item.Accelerator != openInBrowserKeys.defaults.accelerator() {
				t.Fatalf("accelerator = %q, want %q", item.Accelerator, openInBrowserKeys.defaults.accelerator())
			}
		}
	}
	if !found {
		t.Fatal("Open in Browser missing from View menu")
	}
}
