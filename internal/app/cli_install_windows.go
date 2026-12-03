//go:build windows

package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const cliScriptMarker = ":: Installed by Perch."

func cliScript(executable string) string {
	escaped := strings.ReplaceAll(executable, "%", "%%")
	return "@echo off\r\n" +
		cliScriptMarker + "\r\n" +
		"set \"BIN=" + escaped + "\"\r\n" +
		"if \"%~1\"==\"-h\" (\"%BIN%\" %* & exit /b %errorlevel%)\r\n" +
		"if \"%~1\"==\"--help\" (\"%BIN%\" %* & exit /b %errorlevel%)\r\n" +
		"if \"%~1\"==\"-v\" (\"%BIN%\" %* & exit /b %errorlevel%)\r\n" +
		"if \"%~1\"==\"--version\" (\"%BIN%\" %* & exit /b %errorlevel%)\r\n" +
		"start \"\" \"%BIN%\" %*\r\n"
}

func cliTargetPath() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		base = dir
	}
	return filepath.Join(base, "Perch", "bin", cliCommandName+".cmd"), nil
}

func isPerchManagedScript(path string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	text := string(data)
	if !strings.Contains(text, cliScriptMarker) {
		return "", false
	}
	return text, true
}

func cliInstalledPath() string {
	exe, err := currentExecutablePath()
	if err != nil {
		return ""
	}
	target, err := cliTargetPath()
	if err != nil {
		return ""
	}
	escaped := strings.ReplaceAll(exe, "%", "%%")
	content, managed := isPerchManagedScript(target)
	if managed && strings.Contains(content, "\r\nset \"BIN="+escaped+"\"\r\n") {
		return target
	}
	return ""
}

func installCLI() (cliInstallResult, error) {
	exe, err := currentExecutablePath()
	if err != nil {
		return cliInstallResult{}, err
	}
	target, err := cliTargetPath()
	if err != nil {
		return cliInstallResult{}, err
	}
	if err := installCLITo(target, exe); err != nil {
		return cliInstallResult{}, err
	}
	dir := filepath.Dir(target)
	inPath := addWindowsUserPath(dir) == nil
	if inPath {
		broadcastWindowsEnvironmentChange()
	}
	return cliInstallResult{path: target, inPath: inPath}, nil
}

func installCLITo(target string, executable string) error {
	if _, err := os.Lstat(target); err == nil {
		if _, managed := isPerchManagedScript(target); !managed {
			return fmt.Errorf("%s already exists and was not installed by Perch", target)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(target, []byte(cliScript(executable)), 0o644)
}

func uninstallCLI() (string, error) {
	target, err := cliTargetPath()
	if err != nil {
		return "", err
	}
	if _, managed := isPerchManagedScript(target); !managed {
		return "", nil
	}
	if err := uninstallCLIFrom(target); err != nil {
		return "", err
	}
	if removeWindowsUserPath(filepath.Dir(target)) == nil {
		broadcastWindowsEnvironmentChange()
	}
	return target, nil
}

func uninstallCLIFrom(target string) error {
	if _, managed := isPerchManagedScript(target); !managed {
		return fmt.Errorf("%s was not installed by Perch", target)
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func addWindowsUserPath(dir string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer func() { _ = key.Close() }()
	current, _, err := key.GetStringValue("Path")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	for _, entry := range filepath.SplitList(current) {
		if strings.EqualFold(filepath.Clean(entry), filepath.Clean(dir)) {
			return nil
		}
	}
	next := dir
	if current != "" {
		next = strings.TrimRight(current, ";") + ";" + dir
	}
	return key.SetExpandStringValue("Path", next)
}

func removeWindowsUserPath(dir string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer func() { _ = key.Close() }()
	current, _, err := key.GetStringValue("Path")
	if err != nil {
		return err
	}
	var kept []string
	for _, entry := range filepath.SplitList(current) {
		if entry == "" || strings.EqualFold(filepath.Clean(entry), filepath.Clean(dir)) {
			continue
		}
		kept = append(kept, entry)
	}
	return key.SetExpandStringValue("Path", strings.Join(kept, ";"))
}

// broadcastWindowsEnvironmentChange notifies Explorer and newly opened
// terminals that HKCU\Environment\Path changed.
func broadcastWindowsEnvironmentChange() {
	const (
		hwndBroadcast   = 0xffff
		wmSettingChange = 0x001a
		smtoAbortIfHung = 0x0002
		timeoutMs       = 5000
	)
	envPtr, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	proc := windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")
	var result uintptr
	_, _, _ = proc.Call(
		hwndBroadcast,
		wmSettingChange,
		0,
		uintptr(unsafe.Pointer(envPtr)),
		smtoAbortIfHung,
		timeoutMs,
		uintptr(unsafe.Pointer(&result)),
	)
}
