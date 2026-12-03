//go:build !windows

package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIInstallAndUninstallScript(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "perch")
	exe := "/Applications/Perch Dev/It's Perch.app/Contents/MacOS/Perch"

	if err := installCLITo(target, exe); err != nil {
		t.Fatalf("installCLITo failed: %v", err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&0o111 == 0 {
		t.Errorf("installed script is not executable: %v", info.Mode())
	}
	content, managed := isPerchManagedScript(target)
	if !managed {
		t.Fatal("installed script missing Perch marker")
	}
	wantBin := "BIN='/Applications/Perch Dev/It'\\''s Perch.app/Contents/MacOS/Perch'"
	if !strings.Contains(content, wantBin) {
		t.Errorf("script missing safely quoted BIN line:\n%s", content)
	}

	// Updating an existing Perch-managed script succeeds.
	if err := installCLITo(target, "/Applications/Perch.app/Contents/MacOS/Perch"); err != nil {
		t.Fatalf("updating managed script failed: %v", err)
	}

	// Uninstalling removes the Perch-managed script.
	if err := uninstallCLIFrom(target); err != nil {
		t.Fatalf("uninstallCLIFrom failed: %v", err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("script still exists after uninstall: %v", err)
	}

	// Refuses to overwrite or delete an unrelated binary.
	if err := os.WriteFile(target, []byte("#!/bin/sh\necho custom\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := installCLITo(target, exe); err == nil {
		t.Error("expected installCLITo to refuse overwriting non-Perch file")
	}
	if err := uninstallCLIFrom(target); err == nil {
		t.Error("expected uninstallCLIFrom to refuse deleting non-Perch file")
	}
}

func TestDarwinPathHelpersDetectSystemAndShellPaths(t *testing.T) {
	root := t.TempDir()
	pathsFile := filepath.Join(root, "paths")
	binDir := filepath.Join(root, "usr", "local", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "paths", "# comment\n/usr/bin\n"+binDir+"\n")
	if !darwinPathsFileContains(pathsFile, binDir) {
		t.Errorf("darwinPathsFileContains missed %q", binDir)
	}

	home := filepath.Join(root, "home")
	localBin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(localBin, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, home, ".zprofile", "export PATH=\"$HOME/.local/bin:$PATH\"\neval \"$(/opt/homebrew/bin/brew shellenv)\"\n")
	if !shellProfilesReferenceDir(home, localBin) {
		t.Errorf("shellProfilesReferenceDir missed $HOME/.local/bin")
	}
	if !shellProfilesReferenceDir(home, "/opt/homebrew/bin") {
		t.Errorf("shellProfilesReferenceDir missed brew shellenv")
	}
}
