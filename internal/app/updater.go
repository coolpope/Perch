package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/marukolibro/Perch/locales"
)

const (
	updaterFileName                 = "updater.json"
	updaterCheckInterval            = 24 * time.Hour
	updaterStartupDelay             = 8 * time.Second
	updaterProgressThrottle         = 60 * time.Millisecond
	perchReleasesURL                = "https://github.com/marukolibro/Perch/releases"
	updaterHeroIconSize     float32 = 52
)

// updaterPhase tracks the in-app software update flow rendered inside Settings.
type updaterPhase uint8

const (
	updaterIdle updaterPhase = iota
	updaterChecking
	updaterUpToDate
	updaterAvailable
	updaterDownloading
	updaterInstalling
	updaterReady
	updaterError
	updaterUnavailable
)

// updateCandidate is a newer signed release returned by the updater backend.
type updateCandidate struct {
	version string
	notes   string
	date    time.Time
	install func(ctx context.Context, progress func(downloaded, total int64)) error
}

// updaterBackend abstracts mygo.Updater and mygo.App so production runs talk to
// GitHub Releases with Ed25519 signature verification while tests drive every
// transition deterministically without network access.
type updaterBackend struct {
	enabled  func() bool
	version  func() string
	check    func(ctx context.Context) (*updateCandidate, error)
	relaunch func()
}

func liveUpdaterBackend() *updaterBackend {
	return &updaterBackend{
		enabled: mygo.Updater.Enabled,
		version: mygo.App.Version,
		check: func(ctx context.Context) (*updateCandidate, error) {
			up, err := mygo.Updater.Check(ctx)
			if err != nil || up == nil {
				return nil, err
			}
			return &updateCandidate{
				version: up.Version,
				notes:   up.Notes,
				date:    up.Date,
				install: up.Install,
			}, nil
		},
		relaunch: func() { mygo.App.Relaunch() },
	}
}

type updaterPrefs struct {
	AutomaticChecks    bool      `json:"automaticChecks"`
	AutomaticDownloads bool      `json:"automaticDownloads"`
	LastCheck          time.Time `json:"lastCheck,omitempty"`
	SkippedVersion     string    `json:"skippedVersion,omitempty"`
}

func defaultUpdaterPrefs() updaterPrefs {
	return updaterPrefs{
		AutomaticChecks:    true,
		AutomaticDownloads: false,
	}
}

type updaterSnapshot struct {
	enabled            bool
	version            string
	phase              updaterPhase
	availableVersion   string
	notes              string
	releaseDate        time.Time
	downloaded         int64
	total              int64
	errMsg             string
	installFailed      bool
	lastCheck          time.Time
	automaticChecks    bool
	automaticDownloads bool
}

// updaterController manages signed background checks, manual checks, progress
// tracking, and preference persistence entirely inside Perch's Liquid Glass UI
// without spawning an external legacy dialog window.
type updaterController struct {
	mu            sync.Mutex
	backend       *updaterBackend
	prefsFile     string
	prefs         updaterPrefs
	enabled       bool
	enabledCached bool
	phase         updaterPhase
	candidate     *updateCandidate
	downloaded    int64
	total         int64
	errMsg        string
	installFailed bool
	cancel        context.CancelFunc
	onChange      func()
	bgStarted     bool
	stopBG        chan struct{}
}

func newUpdaterController(backend *updaterBackend) *updaterController {
	return &updaterController{
		backend: backend,
		prefs:   defaultUpdaterPrefs(),
	}
}

func (u *updaterController) configure(prefsFile string, onChange func()) {
	u.mu.Lock()
	u.prefsFile = prefsFile
	u.onChange = onChange
	u.prefs = loadUpdaterPrefs(prefsFile)
	u.mu.Unlock()
	u.refreshEnabled()
}

func (u *updaterController) refreshEnabled() bool {
	enabled := false
	if u.backend != nil && u.backend.enabled != nil {
		enabled = u.backend.enabled()
	}
	u.mu.Lock()
	u.enabled = enabled
	u.enabledCached = true
	u.mu.Unlock()
	return enabled
}

func (u *updaterController) notify() {
	u.mu.Lock()
	fn := u.onChange
	u.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (u *updaterController) startBackground() {
	u.mu.Lock()
	if u.bgStarted {
		u.mu.Unlock()
		return
	}
	u.bgStarted = true
	stop := make(chan struct{})
	u.stopBG = stop
	u.mu.Unlock()

	go func() {
		timer := time.NewTimer(updaterStartupDelay)
		defer timer.Stop()
		select {
		case <-stop:
			return
		case <-timer.C:
		}
		u.maybeBackgroundCheck()
		ticker := time.NewTicker(updaterCheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				u.maybeBackgroundCheck()
			}
		}
	}()
}

func (u *updaterController) maybeBackgroundCheck() {
	if !u.refreshEnabled() {
		return
	}
	u.mu.Lock()
	auto := u.prefs.AutomaticChecks
	last := u.prefs.LastCheck
	busy := u.phase == updaterChecking || u.phase == updaterDownloading || u.phase == updaterInstalling || u.phase == updaterReady
	u.mu.Unlock()
	if !auto || busy {
		return
	}
	if !last.IsZero() && time.Since(last) < updaterCheckInterval {
		return
	}
	u.check(false)
}

func (u *updaterController) checkManual() {
	u.check(true)
}

func (u *updaterController) check(manual bool) {
	if u == nil || u.backend == nil || u.backend.check == nil {
		return
	}
	u.mu.Lock()
	if u.phase == updaterDownloading || u.phase == updaterInstalling || u.phase == updaterReady {
		u.mu.Unlock()
		return
	}
	if u.phase == updaterChecking {
		u.mu.Unlock()
		return
	}
	u.mu.Unlock()

	if !u.refreshEnabled() {
		if manual {
			u.mu.Lock()
			u.phase = updaterUnavailable
			u.errMsg = ""
			u.installFailed = false
			u.mu.Unlock()
			u.notify()
		}
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	u.mu.Lock()
	if u.cancel != nil {
		u.cancel()
	}
	u.cancel = cancel
	if manual {
		u.phase = updaterChecking
		u.errMsg = ""
		u.installFailed = false
	}
	u.mu.Unlock()
	if manual {
		u.notify()
	}

	go func() {
		cand, err := u.backend.check(ctx)
		now := time.Now().UTC()

		u.mu.Lock()
		u.cancel = nil
		if errors.Is(err, context.Canceled) {
			if u.candidate != nil {
				u.phase = updaterAvailable
			} else {
				u.phase = updaterIdle
			}
			u.mu.Unlock()
			u.notify()
			return
		}
		if err != nil {
			if manual {
				u.phase = updaterError
				u.errMsg = friendlyUpdaterError(err)
				u.installFailed = false
			}
			u.mu.Unlock()
			if manual {
				u.notify()
			}
			return
		}

		u.prefs.LastCheck = now
		prefsFile := u.prefsFile
		autoDownload := u.prefs.AutomaticDownloads

		if cand == nil {
			u.candidate = nil
			if manual || u.phase == updaterChecking {
				u.phase = updaterUpToDate
			}
			prefs := u.prefs
			u.mu.Unlock()
			saveUpdaterPrefs(prefsFile, prefs)
			u.notify()
			return
		}

		if !manual && u.prefs.SkippedVersion == cand.version {
			prefs := u.prefs
			u.mu.Unlock()
			saveUpdaterPrefs(prefsFile, prefs)
			return
		}

		if manual && u.prefs.SkippedVersion == cand.version {
			u.prefs.SkippedVersion = ""
		}
		u.candidate = cand
		u.phase = updaterAvailable
		u.errMsg = ""
		u.installFailed = false
		prefs := u.prefs
		u.mu.Unlock()

		saveUpdaterPrefs(prefsFile, prefs)
		u.notify()

		if !manual && autoDownload {
			u.downloadAndInstall()
		}
	}()
}

func (u *updaterController) downloadAndInstall() {
	if u == nil {
		return
	}
	u.mu.Lock()
	cand := u.candidate
	if cand == nil || cand.install == nil || u.phase == updaterDownloading || u.phase == updaterInstalling || u.phase == updaterReady {
		u.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	if u.cancel != nil {
		u.cancel()
	}
	u.cancel = cancel
	u.phase = updaterDownloading
	u.downloaded = 0
	u.total = 0
	u.errMsg = ""
	u.installFailed = false
	u.mu.Unlock()
	u.notify()

	go func() {
		var lastReport time.Time
		err := cand.install(ctx, func(downloaded, total int64) {
			now := time.Now()
			u.mu.Lock()
			u.downloaded = downloaded
			u.total = total
			finished := total > 0 && downloaded >= total
			if finished {
				u.phase = updaterInstalling
			}
			shouldNotify := finished || lastReport.IsZero() || now.Sub(lastReport) >= updaterProgressThrottle
			if shouldNotify {
				lastReport = now
			}
			u.mu.Unlock()
			if shouldNotify {
				u.notify()
			}
		})

		u.mu.Lock()
		u.cancel = nil
		switch {
		case err == nil:
			u.phase = updaterReady
			u.errMsg = ""
			u.installFailed = false
		case errors.Is(err, context.Canceled):
			u.phase = updaterAvailable
			u.downloaded = 0
			u.total = 0
		default:
			u.phase = updaterError
			u.errMsg = friendlyUpdaterError(err)
			u.installFailed = true
		}
		u.mu.Unlock()
		u.notify()
	}()
}

func (u *updaterController) cancelActive() {
	if u == nil {
		return
	}
	u.mu.Lock()
	cancel := u.cancel
	u.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (u *updaterController) skipAvailable() {
	if u == nil {
		return
	}
	u.mu.Lock()
	if u.candidate == nil {
		u.mu.Unlock()
		return
	}
	u.prefs.SkippedVersion = u.candidate.version
	u.candidate = nil
	u.phase = updaterIdle
	u.errMsg = ""
	prefs := u.prefs
	prefsFile := u.prefsFile
	u.mu.Unlock()
	saveUpdaterPrefs(prefsFile, prefs)
	u.notify()
}

func (u *updaterController) relaunch() {
	if u == nil || u.backend == nil || u.backend.relaunch == nil {
		return
	}
	u.backend.relaunch()
}

func (u *updaterController) setAutomaticChecks(on bool) {
	if u == nil {
		return
	}
	u.mu.Lock()
	u.prefs.AutomaticChecks = on
	prefs := u.prefs
	prefsFile := u.prefsFile
	u.mu.Unlock()
	saveUpdaterPrefs(prefsFile, prefs)
	u.notify()
}

func (u *updaterController) setAutomaticDownloads(on bool) {
	if u == nil {
		return
	}
	u.mu.Lock()
	u.prefs.AutomaticDownloads = on
	prefs := u.prefs
	prefsFile := u.prefsFile
	u.mu.Unlock()
	saveUpdaterPrefs(prefsFile, prefs)
	u.notify()
}

func (u *updaterController) availableVersion() string {
	if u == nil {
		return ""
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.candidate == nil {
		return ""
	}
	switch u.phase {
	case updaterAvailable, updaterDownloading, updaterInstalling, updaterReady:
		return strings.TrimSpace(u.candidate.version)
	default:
		return ""
	}
}

func (u *updaterController) snapshot() updaterSnapshot {
	if u == nil {
		return updaterSnapshot{phase: updaterUnavailable}
	}
	u.mu.Lock()
	if !u.enabledCached && u.backend != nil && u.backend.enabled != nil {
		u.enabled = u.backend.enabled()
		u.enabledCached = true
	}
	snap := updaterSnapshot{
		enabled:            u.enabled,
		phase:              u.phase,
		downloaded:         u.downloaded,
		total:              u.total,
		errMsg:             u.errMsg,
		installFailed:      u.installFailed,
		lastCheck:          u.prefs.LastCheck,
		automaticChecks:    u.prefs.AutomaticChecks,
		automaticDownloads: u.prefs.AutomaticDownloads,
	}
	if u.backend != nil && u.backend.version != nil {
		snap.version = strings.TrimSpace(u.backend.version())
	}
	if u.candidate != nil {
		snap.availableVersion = strings.TrimSpace(u.candidate.version)
		snap.notes = strings.TrimSpace(u.candidate.notes)
		snap.releaseDate = u.candidate.date
	}
	u.mu.Unlock()
	if !snap.enabled && snap.phase == updaterIdle {
		snap.phase = updaterUnavailable
	}
	return snap
}

func loadUpdaterPrefs(file string) updaterPrefs {
	prefs := defaultUpdaterPrefs()
	if file == "" {
		return prefs
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return prefs
	}
	if err := json.Unmarshal(data, &prefs); err != nil {
		slog.Warn("read updater preferences", "file", file, "error", err)
		return defaultUpdaterPrefs()
	}
	return prefs
}

func saveUpdaterPrefs(file string, prefs updaterPrefs) {
	if file == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		slog.Warn("create updater folder", "file", file, "error", err)
		return
	}
	data, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return
	}
	if err := os.WriteFile(file, append(data, '\n'), 0o600); err != nil {
		slog.Warn("write updater preferences", "file", file, "error", err)
	}
}

func (a *App) updaterAvailableVersion() string {
	return a.updater.availableVersion()
}

func (a *App) appVersionShort() string {
	v := ""
	if a.updater != nil && a.updater.backend != nil && a.updater.backend.version != nil {
		v = strings.TrimSpace(a.updater.backend.version())
	}
	if v == "" {
		return "dev"
	}
	if !strings.HasPrefix(v, "v") {
		return "v" + v
	}
	return v
}

func formatVersionTag(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if !strings.HasPrefix(v, "v") {
		return "v" + v
	}
	return v
}

func formatVersionLabel(v string) string {
	tag := formatVersionTag(v)
	if tag == "" {
		return locales.CurrentVersionDev()
	}
	return locales.CurrentVersion(tag)
}

func formatMegabytes(bytes int64) string {
	if bytes <= 0 {
		return "0.0 MB"
	}
	mb := float64(bytes) / (1024 * 1024)
	if mb < 0.1 {
		return fmt.Sprintf("%.0f KB", float64(bytes)/1024)
	}
	return fmt.Sprintf("%.1f MB", mb)
}

// updateAvailableDot paints a subtle accent badge on the Settings gear when a
// signed release is waiting to be installed or relaunched.
func (a *App) updateAvailableDot(c *ui.Context) {
	if a.updaterAvailableVersion() == "" {
		return
	}
	ui.Box(c).Absolute().Top(3).Right(3).Size(6, 6).Radius(3).Background(a.activeAccent(c)).PassThrough()
}

// updatesSettingsView renders Perch's native Liquid Glass software update
// experience inline inside Settings — replacing the legacy external dialog.
func (a *App) updatesSettingsView(c *ui.Context) {
	u := a.updater
	snap := u.snapshot()

	a.updaterHeroCard(c, u, snap)

	if u != nil {
		a.settingsGroup(c, "",
			settingLine{
				label:  locales.SettingAutoCheckUpdates(),
				detail: locales.SettingAutoCheckDetail(),
				control: func() {
					on := snap.automaticChecks
					ui.Switch(c, &on).Label(locales.SettingAutoCheckUpdates())
					if on != snap.automaticChecks {
						u.setAutomaticChecks(on)
					}
				},
			},
			settingLine{
				label:  locales.SettingAutoDownloadUpdates(),
				detail: locales.SettingAutoDownloadDetail(),
				control: func() {
					on := snap.automaticDownloads
					ui.Switch(c, &on).Label(locales.SettingAutoDownloadUpdates())
					if on != snap.automaticDownloads {
						u.setAutomaticDownloads(on)
					}
				},
			},
		)
	}

	cliDetail := locales.SettingCLIDetail()
	cliAction := locales.CliActionInstall()
	cliInstalled := a.cliPath != ""
	if cliInstalled {
		cliDetail = locales.SettingCLIInstalledDetail(a.cliPath)
		cliAction = locales.CliActionUninstall()
	}
	cliBusy := a.desktop != nil && a.desktop.cliBusy

	a.settingsGroup(c, "",
		settingLine{
			label:  locales.SettingCLILabel(),
			detail: cliDetail,
			control: func() {
				btn := a.settingsGhostButton(c, cliAction).Disabled(a.desktop == nil || cliBusy)
				if btn.Clicked() && a.desktop != nil && !cliBusy {
					a.desktop.toggleCLIInstall(a, cliInstalled)
				}
			},
		},
		settingLine{
			label:  locales.UpdateSourceLabel(),
			detail: locales.UpdateSourceDetail(),
			control: func() {
				btn := a.settingsGhostButton(c, locales.UpdateViewReleases())
				if btn.Clicked() {
					c.OpenURL(perchReleasesURL)
				}
			},
		},
	)
}

func (a *App) updaterHeroCard(c *ui.Context, u *updaterController, snap updaterSnapshot) {
	colors := a.look.palette
	accent := a.activeAccent(c)
	emerald := colors.added
	if emerald.A == 0 {
		emerald = ui.Hex("#129b58")
	}

	card := a.settingsCardElement(c)
	switch snap.phase {
	case updaterAvailable, updaterDownloading, updaterInstalling:
		card.Border(1, accent.Alpha(0.36))
	case updaterReady:
		card.Border(1, emerald.Alpha(0.42))
	case updaterError:
		card.Border(1, colors.warning.Alpha(0.40))
	}

	card.Children(func() {
		ui.Row(c).FillWidth().Padding(18, 18, 16, 18).Gap(16).AlignItems(ui.Center).Children(func() {
			a.updaterHeroIcon(c, snap, accent, emerald)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
				a.updaterHeroHeadline(c, snap, accent, emerald)
				a.updaterHeroSubtitle(c, snap)
			})
			a.updaterHeroAction(c, u, snap)
		})

		if snap.phase == updaterDownloading || snap.phase == updaterInstalling {
			a.settingsInsetDivider(c)
			a.updaterProgressSection(c, snap, accent)
		}

		if (snap.phase == updaterAvailable || snap.phase == updaterReady) && snap.notes != "" {
			a.settingsInsetDivider(c)
			a.updaterReleaseNotesSection(c, u, snap)
		} else if snap.phase == updaterAvailable && u != nil {
			a.settingsInsetDivider(c)
			ui.Row(c).FillWidth().Padding(10, 18, 12, 18).AlignItems(ui.Center).Children(func() {
				ui.Spacer(c)
				if a.settingsGhostButton(c, locales.UpdateSkipVersion()).Clicked() {
					u.skipAvailable()
				}
			})
		}
	})
}

func (a *App) updaterHeroIcon(c *ui.Context, snap updaterSnapshot, accent ui.Color, emerald ui.Color) {
	colors := a.look.palette
	wrap := ui.Box(c).Size(updaterHeroIconSize, updaterHeroIconSize).Shrink(0)
	wrap.Children(func() {
		shadow := ui.RGBA(15, 23, 42, 0.22)
		if a.look.theme.Dark {
			shadow = ui.RGBA(0, 0, 0, 0.45)
		}
		iconWrap := ui.Box(c).Fill().Center().Radius(12).Shadow(0, 4, 12, 0, shadow)
		iconWrap.Children(func() {
			appIconView(c, updaterHeroIconSize)
		})

		switch snap.phase {
		case updaterUpToDate, updaterReady:
			badge := ui.Box(c).Absolute().Right(-3).Bottom(-3).Size(19, 19).Radius(9.5).Center().
				Background(emerald).Border(2, a.settingsCardBackground())
			badge.Children(func() {
				chromeIconView(c, symCheck, 10.5, ui.Hex("#ffffff"))
			})
		case updaterAvailable:
			badge := ui.Box(c).Absolute().Right(-3).Bottom(-3).Size(19, 19).Radius(9.5).Center().
				Background(accent).Border(2, a.settingsCardBackground())
			badge.Children(func() {
				chromeIconView(c, symDownload, 10.5, colors.accentText)
			})
		case updaterError:
			badge := ui.Box(c).Absolute().Right(-3).Bottom(-3).Size(19, 19).Radius(9.5).Center().
				Background(colors.warning).Border(2, a.settingsCardBackground())
			badge.Children(func() {
				chromeIconView(c, symWarning, 10.5, ui.Hex("#ffffff"))
			})
		}
	})
}

func friendlyUpdaterError(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.TrimSpace(err.Error())
	for _, prefix := range []string{
		"mygo: checking for updates: ",
		"mygo: installing update: ",
		"mygo: ",
	} {
		msg = strings.TrimPrefix(msg, prefix)
	}
	return msg
}

func (a *App) updaterHeroHeadline(c *ui.Context, snap updaterSnapshot, accent ui.Color, emerald ui.Color) {
	colors := a.look.palette
	title := formatVersionLabel(snap.version)
	badgeText := ""
	badgeColor := colors.muted

	switch snap.phase {
	case updaterChecking:
		title = locales.UpdateCheckingTitle()
	case updaterUpToDate:
		title = locales.UpdateUpToDateTitle()
		badgeText = locales.UpdateUpToDateBadge()
		badgeColor = emerald
	case updaterAvailable:
		ver := formatVersionTag(snap.availableVersion)
		title = locales.UpdateAvailableTitle(ver)
	case updaterDownloading:
		title = locales.UpdateDownloadingTitle(formatVersionTag(snap.availableVersion))
	case updaterInstalling:
		title = locales.UpdateInstallingTitle(formatVersionTag(snap.availableVersion))
	case updaterReady:
		title = locales.UpdateReadyTitle(formatVersionTag(snap.availableVersion))
		badgeText = locales.UpdateReadyBadge()
		badgeColor = emerald
	case updaterError:
		if snap.installFailed {
			title = locales.UpdateInstallErrorTitle()
		} else {
			title = locales.UpdateErrorTitle()
		}
	case updaterUnavailable:
		if snap.version == "" {
			title = locales.CurrentVersionDev()
		} else {
			title = locales.UpdateUnavailableTitle()
		}
	}

	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		if snap.phase == updaterChecking || snap.phase == updaterInstalling {
			ui.Spinner(c).Size(14, 14).Shrink(0)
		}
		ui.Text(c, title).FontSize(15).FontWeight(600).LetterSpacing(-0.15)
		if badgeText != "" {
			a.statusPill(c, badgeText, badgeColor)
		}
	})
}

func (a *App) updaterHeroSubtitle(c *ui.Context, snap updaterSnapshot) {
	colors := a.look.palette
	detail := ""
	detailColor := colors.muted

	switch snap.phase {
	case updaterChecking:
		detail = locales.UpdateCheckingDetail()
	case updaterUpToDate, updaterIdle:
		ver := formatVersionLabel(snap.version)
		if !snap.lastCheck.IsZero() {
			detail = ver + "  ·  " + locales.UpdateLastChecked(snap.lastCheck.Local().Format("2006-01-02 15:04"))
		} else {
			detail = ver + "  ·  " + locales.UpdateSignedDetail()
		}
	case updaterAvailable:
		cur := formatVersionTag(snap.version)
		next := formatVersionTag(snap.availableVersion)
		if cur != "" && next != "" {
			detail = cur + " → " + next
		} else {
			detail = locales.UpdateAvailableDetail(next)
		}
		if !snap.releaseDate.IsZero() {
			detail += "  ·  " + snap.releaseDate.Local().Format("2006-01-02")
		}
	case updaterDownloading:
		cur := formatVersionTag(snap.version)
		next := formatVersionTag(snap.availableVersion)
		if cur != "" && next != "" {
			detail = cur + " → " + next
		}
		if snap.total > 0 {
			pct := min(100, int(snap.downloaded*100/snap.total))
			if detail != "" {
				detail += fmt.Sprintf("  ·  %d%%", pct)
			} else {
				detail = fmt.Sprintf("%d%%", pct)
			}
		} else if detail == "" {
			detail = locales.UpdateCheckingDetail()
		}
	case updaterInstalling:
		detail = locales.UpdateInstallingDetail()
	case updaterReady:
		detail = locales.UpdateReadyDetail()
	case updaterError:
		detail = snap.errMsg
		detailColor = colors.warning
	case updaterUnavailable:
		detail = locales.UpdateDevDetail()
	}

	if detail != "" {
		ui.Text(c, detail).FontSize(smallFontSize - 0.5).TextColor(detailColor)
	}
}

func (a *App) updaterHeroAction(c *ui.Context, u *updaterController, snap updaterSnapshot) {
	canCheck := u != nil && u.backend != nil && u.backend.check != nil
	switch snap.phase {
	case updaterChecking, updaterDownloading:
		btn := a.glassActionButton(c, locales.Cancel())
		if btn.Clicked() && u != nil {
			u.cancelActive()
		}
	case updaterInstalling:
		// Non-cancellable atomic verification/replacement step.
	case updaterAvailable:
		btn := a.glassTintButton(c, locales.UpdateInstallNow())
		if btn.Clicked() && u != nil {
			u.downloadAndInstall()
		}
	case updaterReady:
		btn := a.glassTintButton(c, locales.UpdateRelaunchNow())
		if btn.Clicked() && u != nil {
			u.relaunch()
		}
	case updaterError:
		btn := a.glassTintButton(c, locales.UpdateRetry())
		if btn.Clicked() && u != nil {
			if snap.installFailed && snap.availableVersion != "" {
				u.downloadAndInstall()
			} else {
				u.checkManual()
			}
		}
	default:
		btn := a.glassActionButton(c, locales.CheckForUpdates())
		btn.Disabled(!canCheck)
		if canCheck && btn.Clicked() {
			u.checkManual()
		}
	}
}

func (a *App) updaterProgressSection(c *ui.Context, snap updaterSnapshot, accent ui.Color) {
	colors := a.look.palette
	pct := float32(0)
	if snap.phase == updaterInstalling {
		pct = 100
	} else if snap.total > 0 {
		pct = min(100, max(2, float32(snap.downloaded)*100/float32(snap.total)))
	}

	ui.Column(c).FillWidth().Padding(12, 18, 16, 18).Gap(8).Children(func() {
		track := ui.Box(c).FillWidth().Height(6).Radius(3).Background(a.sidebarPillFill(false)).Clip()
		track.Children(func() {
			if pct > 0 {
				ui.Box(c).FillHeight().WidthPercent(pct).Radius(3).Background(accent)
			} else {
				ui.Box(c).FillHeight().WidthPercent(28).Radius(3).Background(accent.Alpha(0.72))
			}
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			left := locales.UpdateInstallingDetail()
			if snap.phase == updaterDownloading {
				left = locales.UpdateSourceDetail()
			}
			ui.Text(c, left).FontSize(smallFontSize - 1).TextColor(colors.muted)
			ui.Spacer(c)
			if snap.total > 0 {
				right := fmt.Sprintf("%s / %s", formatMegabytes(snap.downloaded), formatMegabytes(snap.total))
				ui.Text(c, right).Font("monospace").FontSize(smallFontSize - 1).TextColor(colors.muted)
			}
		})
	})
}

func (a *App) updaterReleaseNotesSection(c *ui.Context, u *updaterController, snap updaterSnapshot) {
	colors := a.look.palette
	ui.Column(c).FillWidth().Padding(12, 18, 16, 18).Gap(8).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.UpdateReleaseNotes()).FontSize(smallFontSize).FontWeight(600).TextColor(colors.muted)
			ui.Spacer(c)
			if snap.phase == updaterAvailable && u != nil {
				if a.settingsGhostButton(c, locales.UpdateSkipVersion()).Clicked() {
					u.skipAvailable()
				}
			}
		})
		well := ui.Box(c).FillWidth().Radius(radiusControl).Background(a.settingsRecessedBackground()).
			Border(1, colors.border.Alpha(0.75)).Clip()
		well.Children(func() {
			ui.Scroll(c).FillWidth().MaxHeight(152).Children(func() {
				ui.Box(c).FillWidth().Padding(10, 12).Children(func() {
					markdown.View(c, snap.notes, a.hoverOptions()).FillWidth()
				})
			})
		})
	})
}

func (a *App) statusPill(c *ui.Context, label string, tone ui.Color) {
	ui.Box(c).Padding(2, 8).Radius(radiusPill).Background(tone.Alpha(0.14)).Shrink(0).Children(func() {
		ui.Text(c, label).FontSize(smallFontSize - 1).FontWeight(600).TextColor(tone).MaxLines(1)
	})
}
