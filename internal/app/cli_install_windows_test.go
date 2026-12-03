//go:build windows

package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIInstallAndUninstallWindowsScript(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "perch.cmd")
	exe := `C:\Program Files\Perch 100%\Perch.exe`

	if err := installCLITo(target, exe); err != nil {
		t.Fatalf("installCLITo failed: %v", err)
	}
	content, managed := isPerchManagedScript(target)
	if !managed {
		t.Fatal("installed script missing Perch marker")
	}
	wantBin := `set "BIN=C:\Program Files\Perch 100%%\Perch.exe"`
	if !strings.Contains(content, wantBin) {
		t.Errorf("script missing safely escaped BIN line:\n%s", content)
	}

	// Updating an existing Perch-managed script succeeds.
	if err := installCLITo(target, `C:\Perch\Perch.exe`); err != nil {
		t.Fatalf("updating managed script failed: %v", err)
	}

	// Uninstalling removes the Perch-managed script.
	if err := uninstallCLIFrom(target); err != nil {
		t.Fatalf("uninstallCLIFrom failed: %v", err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("script still exists after uninstall: %v", err)
	}

	// Refuses to overwrite or delete an unrelated script.
	if err := os.WriteFile(target, []byte("@echo off\r\necho custom\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := installCLITo(target, exe); err == nil {
		t.Error("expected installCLITo to refuse overwriting non-Perch file")
	}
	if err := uninstallCLIFrom(target); err == nil {
		t.Error("expected uninstallCLIFrom to refuse deleting non-Perch file")
	}
}
