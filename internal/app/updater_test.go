package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/marukolibro/Perch/locales"
)

func waitForCondition(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for updater state transition")
}

func TestUpdatesSettingsPageAndInlineFlow(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "main.go", "package main\n")

	// 1. Without an updater controller (dev/test mode), opening Updates renders
	// safely and shows the development label.
	a, tester := openWorkspace(t, root)
	a.showSettingsPage(settingsUpdates)
	tester.Frame()
	if !tester.HasText(locales.CurrentVersionDev()) {
		t.Fatalf("dev updates page missing dev version label: %q", tester.Texts())
	}

	// 2. Wire a controlled backend and verify full inline flow:
	// up-to-date -> available (with Markdown notes) -> downloading -> ready -> relaunch.
	prefsFile := filepath.Join(t.TempDir(), "updater.json")
	var relaunched atomic.Int32
	installGate := make(chan struct{})
	checkMode := atomic.Int32{} // 0=up-to-date, 1=available, 2=error

	ctrl := newUpdaterController(&updaterBackend{
		enabled: func() bool { return true },
		version: func() string { return "0.2.2" },
		check: func(_ context.Context) (*updateCandidate, error) {
			switch checkMode.Load() {
			case 1:
				return &updateCandidate{
					version: "0.2.3",
					notes:   "- Redesigned Liquid Glass Settings\n- Inline software updater with progress bar",
					date:    time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC),
					install: func(ctx context.Context, progress func(downloaded, total int64)) error {
						progress(700_000, 1_400_000)
						select {
						case <-installGate:
						case <-ctx.Done():
							return ctx.Err()
						}
						progress(1_400_000, 1_400_000)
						return nil
					},
				}, nil
			case 2:
				return nil, errors.New("network unreachable")
			default:
				return nil, nil
			}
		},
		relaunch: func() { relaunched.Add(1) },
	})
	ctrl.configure(prefsFile, nil)
	a.updater = ctrl
	tester.Frame()

	// Check for updates when already up to date.
	if err := tester.Click(locales.CheckForUpdates()); err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, func() bool { return ctrl.snapshot().phase == updaterUpToDate })
	tester.Frame()
	if !tester.HasText(locales.UpdateUpToDateTitle()) {
		t.Fatalf("missing up-to-date headline: %q", tester.Texts())
	}

	// Toggle Automatic Checks and Automatic Downloads and verify persistence.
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
	if ctrl.snapshot().automaticChecks {
		t.Fatal("AutomaticChecks switch did not toggle off")
	}
	clickSwitch(locales.SettingAutoDownloadUpdates())
	if !ctrl.snapshot().automaticDownloads {
		t.Fatal("AutomaticDownloads switch did not toggle on")
	}
	reloaded := loadUpdaterPrefs(prefsFile)
	if reloaded.AutomaticChecks || !reloaded.AutomaticDownloads || reloaded.LastCheck.IsZero() {
		t.Fatalf("persisted prefs = %+v", reloaded)
	}

	// Simulate check failure and verify inline error + retry button.
	checkMode.Store(2)
	if err := tester.Click(locales.CheckForUpdates()); err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, func() bool { return ctrl.snapshot().phase == updaterError })
	tester.Frame()
	if !tester.HasText(locales.UpdateErrorTitle()) || !tester.HasText("network unreachable") {
		t.Fatalf("missing inline error UI: %q", tester.Texts())
	}

	// Retry when a new version is available; verify inline Markdown release notes.
	checkMode.Store(1)
	if err := tester.Click(locales.UpdateRetry()); err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, func() bool { return ctrl.snapshot().phase == updaterAvailable })
	tester.Frame()
	if !tester.HasText(locales.UpdateAvailableTitle("v0.2.3")) {
		t.Fatalf("missing available headline: %q", tester.Texts())
	}
	if !tester.HasText("Redesigned Liquid Glass Settings") {
		t.Fatalf("missing inline release notes: %q", tester.Texts())
	}
	if a.updaterAvailableVersion() != "0.2.3" {
		t.Fatalf("updaterAvailableVersion() = %q, want 0.2.3", a.updaterAvailableVersion())
	}

	// Start download and verify inline progress state before completing.
	if err := tester.Click(locales.UpdateInstallNow()); err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, func() bool {
		s := ctrl.snapshot()
		return s.phase == updaterDownloading && s.downloaded == 700_000
	})
	tester.Frame()
	if !tester.HasText(locales.UpdateDownloadingTitle("v0.2.3")) {
		t.Fatalf("missing downloading state: %q", tester.Texts())
	}

	close(installGate)
	waitForCondition(t, func() bool { return ctrl.snapshot().phase == updaterReady })
	tester.Frame()
	if !tester.HasText(locales.UpdateReadyTitle("v0.2.3")) {
		t.Fatalf("missing ready state: %q", tester.Texts())
	}
	if err := tester.Click(locales.UpdateRelaunchNow()); err != nil {
		t.Fatal(err)
	}
	if relaunched.Load() != 1 {
		t.Fatalf("relaunch count = %d, want 1", relaunched.Load())
	}

	// Closing Settings still renders the sidebar gear button cleanly.
	a.settingsOpen = false
	tester.Frame()
	if _, ok := tester.Find(locales.SettingsTitle()); !ok {
		t.Fatal("Settings gear button not found in sidebar footer")
	}
}

func TestDesktopMenuCheckForUpdatesOpensInlineSettings(t *testing.T) {
	d, focused := newTestDesktop(t)
	checked := make(chan struct{}, 1)
	d.updater = newUpdaterController(&updaterBackend{
		enabled: func() bool { return true },
		version: func() string { return "0.2.2" },
		check: func(_ context.Context) (*updateCandidate, error) {
			select {
			case checked <- struct{}{}:
			default:
			}
			return nil, nil
		},
	})

	// Menu includes Check for Updates right after About.
	perchItems := d.menu().Items()[0].Submenu
	found := false
	for _, item := range perchItems {
		if strings.Contains(item.Label, locales.CheckForUpdates()) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("Perch menu missing Check for Updates item: %+v", perchItems)
	}

	// Triggering showUpdatesAndCheck opens a window on Settings -> Updates and checks inline.
	d.showUpdatesAndCheck(nil)
	if len(d.windows) != 1 {
		t.Fatalf("expected 1 window, got %d", len(d.windows))
	}
	win := d.windows[0]
	if !win.settingsOpen || win.settingsPage != settingsUpdates {
		t.Fatalf("settingsOpen=%v page=%v, want Updates open", win.settingsOpen, win.settingsPage)
	}
	if len(*focused) == 0 || (*focused)[len(*focused)-1] != win {
		t.Fatal("window was not focused")
	}
	select {
	case <-checked:
	case <-time.After(2 * time.Second):
		t.Fatal("menu action did not trigger inline update check")
	}
}
