package manifest

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"omnipack/pkg/models"
)

func TestManifestSaveAndUninstall(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "manifest_test_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	manifestPath := filepath.Join(tmpDir, "manifest.json")
	appsDir := filepath.Join(tmpDir, "apps")
	_ = os.MkdirAll(appsDir, 0755)

	store := &Store{
		manifestPath: manifestPath,
		appsDir:      appsDir,
	}

	// Create dummy app files (including a read-only subdirectory to verify forced cleanup)
	appDir := filepath.Join(appsDir, "testapp")
	roDir := filepath.Join(appDir, "readonly_sub")
	_ = os.MkdirAll(roDir, 0755)
	_ = os.WriteFile(filepath.Join(roDir, "locked.txt"), []byte("locked"), 0444)
	_ = os.Chmod(roDir, 0555)
	dummyBin := filepath.Join(appDir, "testapp_bin")
	_ = os.WriteFile(dummyBin, []byte("echo hi"), 0755)

	dummySymlink := filepath.Join(tmpDir, "symlink_testapp")
	_ = os.Symlink(dummyBin, dummySymlink)

	dummyDesktop := filepath.Join(tmpDir, "testapp.desktop")
	_ = os.WriteFile(dummyDesktop, []byte("[Desktop Entry]"), 0644)

	dummyShortcut := filepath.Join(tmpDir, "desktop_shortcut.desktop")
	_ = os.WriteFile(dummyShortcut, []byte("[Desktop Entry]"), 0755)

	dummyIcon := filepath.Join(tmpDir, "testapp.png")
	_ = os.WriteFile(dummyIcon, []byte("iconbytes"), 0644)

	app := models.InstalledApp{
		Name:            "testapp",
		DisplayName:     "TestApp",
		Version:         "1.0.0",
		Source:          "archive",
		InstallDir:      appDir,
		ExecutablePath:  dummyBin,
		DesktopEntry:    dummyDesktop,
		DesktopShortcut: dummyShortcut,
		IconPath:        dummyIcon,
		InstalledIcons:  []string{dummyIcon},
		InstalledAt:     time.Now(),
		Symlinks:        []string{dummySymlink},
	}

	if err := store.SaveApp(app); err != nil {
		t.Fatalf("SaveApp failed: %v", err)
	}

	list, err := store.ListInstalled()
	if err != nil {
		t.Fatalf("ListInstalled failed: %v", err)
	}
	if len(list) != 1 || list[0].Name != "testapp" {
		t.Fatalf("Expected 1 app, got %v", list)
	}

	// Test case-insensitive uninstallation ("TestApp")
	if err := store.UninstallApp("TestApp"); err != nil {
		t.Fatalf("UninstallApp failed: %v", err)
	}

	// Verify all files were cleanly removed
	if _, err := os.Stat(dummySymlink); !os.IsNotExist(err) {
		t.Errorf("Symlink %q was not removed", dummySymlink)
	}
	if _, err := os.Stat(dummyDesktop); !os.IsNotExist(err) {
		t.Errorf("Desktop entry %q was not removed", dummyDesktop)
	}
	if _, err := os.Stat(dummyShortcut); !os.IsNotExist(err) {
		t.Errorf("Desktop shortcut %q was not removed", dummyShortcut)
	}
	if _, err := os.Stat(dummyIcon); !os.IsNotExist(err) {
		t.Errorf("Installed icon %q was not removed", dummyIcon)
	}
	if _, err := os.Stat(appDir); !os.IsNotExist(err) {
		t.Errorf("Install dir %q was not removed", appDir)
	}

	// Verify manifest is empty
	listAfter, err := store.ListInstalled()
	if err != nil {
		t.Fatalf("ListInstalled failed: %v", err)
	}
	if len(listAfter) != 0 {
		t.Errorf("Expected 0 apps in manifest, got %d", len(listAfter))
	}
}
