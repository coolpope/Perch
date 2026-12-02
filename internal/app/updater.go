package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"github.com/marukolibro/Perch/locales"
)

// updaterBridge wraps MyGo's native updater plugin so production builds talk
// directly to the Sparkle-style updater window while headless tests can run
// without registering the process-global plugin or inject a stub.
type updaterBridge struct {
	enabled               func() bool
	version               func() string
	check                 func()
	automaticChecks       func() bool
	setAutomaticChecks    func(bool)
	automaticDownloads    func() bool
	setAutomaticDownloads func(bool)
	lastCheck             func() time.Time
	availableVersion      func() string
	onChange              func(func()) func()
	menuItem              func() *mygo.MenuItem
}

var desktopUpdater *updaterBridge

// EnableUpdater wires Perch's desktop menu and Settings page to MyGo's native
// updater plugin. Call it right after mygo.Use(native.Plugin) in main.
func EnableUpdater() {
	desktopUpdater = liveUpdaterBridge()
}

func liveUpdaterBridge() *updaterBridge {
	return &updaterBridge{
		enabled:               mygo.Updater.Enabled,
		version:               mygo.App.Version,
		check:                 updater.CheckForUpdates,
		automaticChecks:       updater.AutomaticChecks,
		setAutomaticChecks:    updater.SetAutomaticChecks,
		automaticDownloads:    updater.AutomaticDownloads,
		setAutomaticDownloads: updater.SetAutomaticDownloads,
		lastCheck:             updater.LastCheck,
		availableVersion:      updater.AvailableVersion,
		onChange:              updater.OnChange,
		menuItem:              updater.MenuItem,
	}
}

func (a *App) updaterAvailableVersion() string {
	if a.updater == nil || a.updater.availableVersion == nil {
		return ""
	}
	return strings.TrimSpace(a.updater.availableVersion())
}

func formatVersionLabel(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return locales.CurrentVersionDev()
	}
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	return locales.CurrentVersion(v)
}

func (a *App) updaterDetailText(u *updaterBridge) string {
	if u == nil {
		return locales.UpdateDevDetail()
	}
	if avail := a.updaterAvailableVersion(); avail != "" {
		if !strings.HasPrefix(avail, "v") {
			avail = "v" + avail
		}
		return locales.UpdateAvailableDetail(avail)
	}
	if u.enabled != nil && !u.enabled() {
		return locales.UpdateDevDetail()
	}
	if u.lastCheck != nil {
		if t := u.lastCheck(); !t.IsZero() {
			return locales.UpdateLastChecked(t.Local().Format("2006-01-02 15:04"))
		}
	}
	return locales.UpdateSignedDetail()
}

// updateAvailableDot paints a subtle accent badge on the Settings gear when a
// signed release is waiting to be installed.
func (a *App) updateAvailableDot(c *ui.Context) {
	if a.updaterAvailableVersion() == "" {
		return
	}
	ui.Box(c).Absolute().Top(3).Right(3).Size(6, 6).Radius(3).Background(a.activeAccent(c)).PassThrough()
}

// updatesSettingsView renders the Updates page inside Settings.
func (a *App) updatesSettingsView(c *ui.Context) {
	u := a.updater
	version := ""
	if u != nil && u.version != nil {
		version = u.version()
	}
	canCheck := u != nil && u.check != nil
	avail := a.updaterAvailableVersion()

	a.settingsGroup(c, "",
		settingLine{
			label:  formatVersionLabel(version),
			detail: a.updaterDetailText(u),
			control: func() {
				var btn ui.Element
				if avail != "" {
					btn = a.glassTintButton(c, locales.CheckForUpdates())
				} else {
					btn = a.glassActionButton(c, locales.CheckForUpdates())
				}
				btn.Disabled(!canCheck)
				if canCheck && btn.Clicked() {
					u.check()
				}
			},
		},
	)

	if u == nil || u.automaticChecks == nil || u.setAutomaticChecks == nil || u.automaticDownloads == nil || u.setAutomaticDownloads == nil {
		return
	}
	autoCheck := u.automaticChecks()
	autoDownload := u.automaticDownloads()
	a.settingsGroup(c, "",
		settingLine{
			label:  locales.SettingAutoCheckUpdates(),
			detail: locales.SettingAutoCheckDetail(),
			control: func() {
				on := autoCheck
				ui.Switch(c, &on).Label(locales.SettingAutoCheckUpdates())
				if on != autoCheck {
					u.setAutomaticChecks(on)
				}
			},
		},
		settingLine{
			label:  locales.SettingAutoDownloadUpdates(),
			detail: locales.SettingAutoDownloadDetail(),
			control: func() {
				on := autoDownload
				ui.Switch(c, &on).Label(locales.SettingAutoDownloadUpdates())
				if on != autoDownload {
					u.setAutomaticDownloads(on)
				}
			},
		},
	)
}
