package manifest

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"omnipack/pkg/models"
)

type Store struct {
	mu           sync.RWMutex
	manifestPath string
	appsDir      string
}

func NewStore() (*Store, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	baseDir := filepath.Join(home, ".local", "share", "lpm")
	appsDir := filepath.Join(baseDir, "apps")
	if err := os.MkdirAll(appsDir, 0755); err != nil {
		return nil, err
	}

	binDir := filepath.Join(home, ".local", "bin")
	_ = os.MkdirAll(binDir, 0755)

	desktopDir := filepath.Join(home, ".local", "share", "applications")
	_ = os.MkdirAll(desktopDir, 0755)

	manifestPath := filepath.Join(baseDir, "manifest.json")
	store := &Store{
		manifestPath: manifestPath,
		appsDir:      appsDir,
	}

	// Initialize file if not exists
	if _, err := os.Stat(manifestPath); os.IsNotExist(err) {
		_ = store.saveRaw(map[string]models.InstalledApp{})
	}

	return store, nil
}

func (s *Store) GetAppsDir() string {
	return s.appsDir
}

func (s *Store) loadRaw() (map[string]models.InstalledApp, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	data, err := os.ReadFile(s.manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return make(map[string]models.InstalledApp), nil
		}
		return nil, err
	}

	var apps map[string]models.InstalledApp
	if err := json.Unmarshal(data, &apps); err != nil {
		return make(map[string]models.InstalledApp), nil
	}
	return apps, nil
}

func (s *Store) saveRaw(apps map[string]models.InstalledApp) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := json.MarshalIndent(apps, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.manifestPath, data, 0644)
}

// SaveApp adds or updates an application record
func (s *Store) SaveApp(app models.InstalledApp) error {
	apps, err := s.loadRaw()
	if err != nil {
		return err
	}

	if app.InstalledAt.IsZero() {
		app.InstalledAt = time.Now()
	}

	if app.InstallDir != "" {
		app.SizeMB = calculateDirSizeMB(app.InstallDir)
	}

	apps[app.Name] = app
	return s.saveRaw(apps)
}

// ListInstalled returns all sideloaded/direct apps
func (s *Store) ListInstalled() ([]models.InstalledApp, error) {
	apps, err := s.loadRaw()
	if err != nil {
		return nil, err
	}

	result := make([]models.InstalledApp, 0, len(apps))
	for _, app := range apps {
		if app.InstallDir != "" {
			app.SizeMB = calculateDirSizeMB(app.InstallDir)
		}
		result = append(result, app)
	}
	return result, nil
}

// UninstallApp performs a 100% clean uninstallation of a direct installed app
func (s *Store) UninstallApp(name string) error {
	apps, err := s.loadRaw()
	if err != nil {
		return err
	}

	// Case-insensitive lookup fallback
	targetKey := name
	app, exists := apps[targetKey]
	if !exists {
		for k, a := range apps {
			if strings.EqualFold(k, name) || strings.EqualFold(a.Name, name) || strings.EqualFold(a.DisplayName, name) {
				targetKey = k
				app = a
				exists = true
				break
			}
		}
	}

	if !exists {
		return fmt.Errorf("app %s not found in manifest", name)
	}

	home, _ := os.UserHomeDir()

	// 1. Remove all created symlinks
	for _, symlink := range app.Symlinks {
		_ = os.Remove(symlink)
	}
	if home != "" {
		binFallback := filepath.Join(home, ".local", "bin", app.Name)
		if fi, err := os.Lstat(binFallback); err == nil && (fi.Mode()&os.ModeSymlink != 0) {
			_ = os.Remove(binFallback)
		}
	}

	// 2. Remove desktop entries (in applications menu)
	if app.DesktopEntry != "" {
		_ = os.Remove(app.DesktopEntry)
	}
	if home != "" {
		appDesktopFallback := filepath.Join(home, ".local", "share", "applications", app.Name+".desktop")
		_ = os.Remove(appDesktopFallback)
		if app.DisplayName != "" && !strings.EqualFold(app.DisplayName, app.Name) {
			displayDesktop := filepath.Join(home, ".local", "share", "applications", app.DisplayName+".desktop")
			if desktopReferencesApp(displayDesktop, app) {
				_ = os.Remove(displayDesktop)
			}
		}
	}

	// 3. Remove desktop shortcut on ~/Desktop
	if app.DesktopShortcut != "" {
		_ = os.Remove(app.DesktopShortcut)
	}
	if desktopDir := getDesktopDir(); desktopDir != "" {
		_ = os.Remove(filepath.Join(desktopDir, app.Name+".desktop"))
		if app.DisplayName != "" && !strings.EqualFold(app.DisplayName, app.Name) {
			displayShortcut := filepath.Join(desktopDir, app.DisplayName+".desktop")
			if desktopReferencesApp(displayShortcut, app) {
				_ = os.Remove(displayShortcut)
			}
		}
	}

	// 4. Remove installed icons
	for _, icon := range app.InstalledIcons {
		_ = os.Remove(icon)
	}
	if home != "" {
		for _, ext := range []string{".png", ".svg"} {
			_ = os.Remove(filepath.Join(home, ".local", "share", "icons", "hicolor", "256x256", "apps", app.Name+ext))
			_ = os.Remove(filepath.Join(home, ".local", "share", "pixmaps", app.Name+ext))
		}
	}

	// 5. Remove application installation directory (ensure owner-writable so read-only dirs don't fail)
	if app.InstallDir != "" && app.InstallDir != "/" && app.InstallDir != "." && app.InstallDir != home {
		if err := removeAllForce(app.InstallDir); err != nil {
			return fmt.Errorf("failed to remove install directory %s: %w", app.InstallDir, err)
		}
	}

	// 6. Update desktop database and icon cache if available
	if home != "" {
		desktopDir := filepath.Join(home, ".local", "share", "applications")
		_ = exec.Command("update-desktop-database", desktopDir).Run()
		hicolorRoot := filepath.Join(home, ".local", "share", "icons", "hicolor")
		_ = exec.Command("gtk-update-icon-cache", "-f", "-t", hicolorRoot).Run()
	}

	// 7. Remove from manifest
	delete(apps, targetKey)
	return s.saveRaw(apps)
}

func getDesktopDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	if out, err := exec.Command("xdg-user-dir", "DESKTOP").Output(); err == nil {
		dir := strings.TrimSpace(string(out))
		if dir != "" && dir != home {
			if stat, err := os.Stat(dir); err == nil && stat.IsDir() {
				return dir
			}
		}
	}
	desktop := filepath.Join(home, "Desktop")
	if stat, err := os.Stat(desktop); err == nil && stat.IsDir() {
		return desktop
	}
	return ""
}

func calculateDirSizeMB(path string) float64 {
	var totalBytes int64
	_ = filepath.Walk(path, func(_ string, info fs.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		if !info.IsDir() {
			totalBytes += info.Size()
		}
		return nil
	})
	return float64(totalBytes) / (1024 * 1024)
}

func removeAllForce(root string) error {
	if err := os.RemoveAll(root); err == nil {
		return nil
	}
	// Make read-only directories/files owner-writable, then retry
	_ = filepath.Walk(root, func(p string, info fs.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		if info.IsDir() {
			_ = os.Chmod(p, info.Mode()|0700)
		} else {
			_ = os.Chmod(p, info.Mode()|0200)
		}
		return nil
	})
	return os.RemoveAll(root)
}

func desktopReferencesApp(desktopPath string, app models.InstalledApp) bool {
	data, err := os.ReadFile(desktopPath)
	if err != nil {
		return false
	}
	content := string(data)
	if app.InstallDir != "" && strings.Contains(content, app.InstallDir) {
		return true
	}
	if app.ExecutablePath != "" && strings.Contains(content, app.ExecutablePath) {
		return true
	}
	for _, sym := range app.Symlinks {
		if sym != "" && strings.Contains(content, sym) {
			return true
		}
	}
	return false
}
