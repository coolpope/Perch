package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/marukolibro/Perch/locales"
)

func TestUpdatesSettingsPageAndMenuIntegration(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "main.go", "package main\n")

	// 1. Without an updater plugin registered (dev/test mode), opening the
	// Updates page in Settings renders safely without panicking.
	a, tester := openWorkspace(t, root)
	a.showSettings()
	a.chooseSettingsPage(settingsUpdates)
	tester.Frame()
	if !tester.HasText(locales.CurrentVersionDev()) {
		t.Fatalf("dev updates page missing dev version label: %q", tester.Texts())
	}

	// 2. With a live-shaped updaterBridge, version, last check, switches, and
	// Check for Updates button all wire bidirectionally.
	checked := 0
	autoChecks := true
	autoDownloads := false
	avail := ""
	last := time.Date(2026, 12, 2, 15, 30, 0, 0, time.Local)
	a.updater = &updaterBridge{
		enabled:               func() bool { return true },
		version:               func() string { return "0.2.0" },
		check:                 func() { checked++ },
		automaticChecks:       func() bool { return autoChecks },
		setAutomaticChecks:    func(on bool) { autoChecks = on },
		automaticDownloads:    func() bool { return autoDownloads },
		setAutomaticDownloads: func(on bool) { autoDownloads = on },
		lastCheck:             func() time.Time { return last },
		availableVersion:      func() string { return avail },
	}
	tester.Frame()

	if !tester.HasText(locales.CurrentVersion("v0.2.0")) {
		t.Fatalf("updates page missing version text: %q", tester.Texts())
	}
	if !tester.HasText(locales.UpdateLastChecked(last.Format("2006-01-02 15:04"))) {
		t.Fatalf("updates page missing last-checked text: %q", tester.Texts())
	}

	if err := tester.Click(locales.CheckForUpdates()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if checked != 1 {
		t.Fatalf("check calls = %d, want 1", checked)
	}

	clickSwitch := func(label string) {
		t.Helper()
		sw, found := tester.AccessByRole(ui.RoleSwitch, label)
		if !found {
			t.Fatalf("switch %q not found", label)
		}
		tester.ClickAt(sw.Bounds.X+sw.Bounds.W/2, sw.Bounds.Y+sw.Bounds.H/2)
		tester.Frame()
	}

	clickSwitch(locales.SettingAutoCheckUpdates())
	if autoChecks {
		t.Fatal("AutomaticChecks switch did not toggle off")
	}

	clickSwitch(locales.SettingAutoDownloadUpdates())
	if !autoDownloads {
		t.Fatal("AutomaticDownloads switch did not toggle on")
	}

	// 3. When a newer release is available, show the available-version detail
	// and highlight the primary action button.
	avail = "0.2.1"
	tester.Frame()
	if !tester.HasText(locales.UpdateAvailableDetail("v0.2.1")) {
		t.Fatalf("missing available version detail: %q", tester.Texts())
	}
	if a.updaterAvailableVersion() != "0.2.1" {
		t.Fatalf("updaterAvailableVersion() = %q, want 0.2.1", a.updaterAvailableVersion())
	}
	// Closing Settings leaves the sidebar gear button rendered with the update dot.
	a.settingsOpen = false
	tester.Frame()
	if _, ok := tester.Find(locales.SettingsTitle()); !ok {
		t.Fatal("Settings gear button not found in sidebar footer")
	}

	// 4. Desktop menu includes updater item right after About when wired.
	d := NewDesktop()
	if m := d.menu(); m == nil {
		t.Fatal("menu without updater returned nil")
	}
	menuAdded := false
	d.updater = &updaterBridge{
		menuItem: func() *mygo.MenuItem {
			menuAdded = true
			return &mygo.MenuItem{Label: locales.CheckForUpdates()}
		},
	}
	_ = d.menu()
	if !menuAdded {
		t.Fatal("Desktop.menu did not include updater menu item")
	}
}
