package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"omnipack/pkg/detector"
	"omnipack/pkg/directinstaller"
	"omnipack/pkg/manifest"
	"omnipack/pkg/models"
	"omnipack/pkg/packagemanager"
)

// App struct
type App struct {
	ctx             context.Context
	systemInfo      models.SystemInfo
	manifestStore   *manifest.Store
	directInstaller *directinstaller.Installer
	packageManager  *packagemanager.Manager
}

// NewApp creates a new App application struct
func NewApp() *App {
	store, err := manifest.NewStore()
	if err != nil {
		fmt.Printf("Warning: failed to initialize manifest store: %v\n", err)
	}

	sysInfo := detector.DetectSystem()
	pkgMgr := packagemanager.NewManager(sysInfo)
	installer := directinstaller.NewInstaller(store)

	return &App{
		systemInfo:      sysInfo,
		manifestStore:   store,
		directInstaller: installer,
		packageManager:  pkgMgr,
	}
}

// startup is called when the app starts
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	// Ensure Omnipack desktop entry and desktop icon exist on startup
	go func() {
		home, err := os.UserHomeDir()
		if err != nil {
			return
		}
		appLauncher := filepath.Join(home, ".local", "share", "applications", "omnipack.desktop")
		desktopDir := getDesktopDir()
		shortcutMissing := desktopDir != "" && !fileExists(filepath.Join(desktopDir, "omnipack.desktop"))
		if !fileExists(appLauncher) || shortcutMissing {
			_, _ = a.CreateOmnipackDesktopIcon()
		}
	}()
}

// GetSystemInfo returns detected OS and package manager details
func (a *App) GetSystemInfo() models.SystemInfo {
	return a.systemInfo
}

// LogMessage emits a log message to the frontend console
func (a *App) log(msg string) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "log:message", msg)
	}
}

// InstallFromURL downloads and installs an app from a web URL
func (a *App) InstallFromURL(url string, customName string) (models.InstallResult, error) {
	a.log(fmt.Sprintf("Starting installation from URL: %s", url))

	progressCb := func(update models.ProgressUpdate) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "install:progress", update)
		}
		a.log(fmt.Sprintf("[%s] %s (%.0f%%)", update.Step, update.Message, update.Percent))
	}

	result, err := a.directInstaller.InstallFromURL(url, customName, progressCb)
	if err != nil {
		a.log(fmt.Sprintf("Installation failed: %v", err))
		return models.InstallResult{}, err
	}

	a.log(fmt.Sprintf("Installed successfully! Binary: %s, Launcher: %s", result.Executable, result.DesktopFile))
	return result, nil
}

// InstallFromFile installs an app from a local archive or AppImage
func (a *App) InstallFromFile(filePath string, customName string) (models.InstallResult, error) {
	a.log(fmt.Sprintf("Starting installation from file: %s", filePath))

	progressCb := func(update models.ProgressUpdate) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "install:progress", update)
		}
		a.log(fmt.Sprintf("[%s] %s (%.0f%%)", update.Step, update.Message, update.Percent))
	}

	result, err := a.directInstaller.InstallFromFile(filePath, customName, "file://"+filePath, progressCb)
	if err != nil {
		a.log(fmt.Sprintf("Installation failed: %v", err))
		return models.InstallResult{}, err
	}

	a.log(fmt.Sprintf("Installed successfully! Binary: %s, Launcher: %s", result.Executable, result.DesktopFile))
	return result, nil
}

// SelectArchiveFile opens a native Linux file chooser dialog
func (a *App) SelectArchiveFile() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("context not ready")
	}

	file, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Select Package, Archive or AppImage",
		Filters: []runtime.FileFilter{
			{
				DisplayName: "All Supported Packages (*.tar.gz, *.tar.xz, *.zip, *.AppImage, *.deb, *.rpm)",
				Pattern:     "*.tar.gz;*.tgz;*.tar.xz;*.tar.bz2;*.zip;*.AppImage;*.appimage;*.deb;*.rpm",
			},
			{
				DisplayName: "Archives (*.tar.gz, *.tar.xz, *.zip)",
				Pattern:     "*.tar.gz;*.tgz;*.tar.xz;*.tar.bz2;*.zip",
			},
			{
				DisplayName: "AppImages (*.AppImage)",
				Pattern:     "*.AppImage;*.appimage",
			},
			{
				DisplayName: "All Files (*.*)",
				Pattern:     "*.*",
			},
		},
	})

	return file, err
}

// GetInstalledApps lists all apps installed via Omnipack + Flatpak
func (a *App) GetInstalledApps() ([]models.InstalledApp, error) {
	allApps := []models.InstalledApp{}

	// Sideloaded / Direct apps
	if a.manifestStore != nil {
		if directApps, err := a.manifestStore.ListInstalled(); err == nil {
			allApps = append(allApps, directApps...)
		}
	}

	// Flatpak apps
	if a.packageManager != nil {
		if flatpakApps, err := a.packageManager.ListFlatpakApps(); err == nil {
			allApps = append(allApps, flatpakApps...)
		}
	}

	return allApps, nil
}

// UninstallApp cleanly removes an app
func (a *App) UninstallApp(appName string, source string) error {
	a.log(fmt.Sprintf("Uninstalling app '%s' (source: %s)...", appName, source))

	if source == "flatpak" || source == "pacman" || source == "apt" || source == "dnf" || source == "snap" {
		out, err := a.packageManager.UninstallPackage(appName, source)
		if strings.TrimSpace(out) != "" {
			a.log(out)
		}
		if err != nil {
			a.log(fmt.Sprintf("Uninstall error: %v", err))
			return err
		}
		// Remove any Desktop shortcut Omnipack created during installation
		if desktopDir := getDesktopDir(); desktopDir != "" {
			_ = os.Remove(filepath.Join(desktopDir, appName+".desktop"))
			_ = os.Remove(filepath.Join(desktopDir, strings.ToLower(appName)+".desktop"))
		}
		if home, hErr := os.UserHomeDir(); hErr == nil {
			_ = exec.Command("update-desktop-database", filepath.Join(home, ".local", "share", "applications")).Run()
		}
		a.log(fmt.Sprintf("Cleanly uninstalled %s via %s", appName, source))
		return nil
	}

	// Direct sideloaded app
	if a.manifestStore != nil {
		err := a.manifestStore.UninstallApp(appName)
		if err != nil {
			a.log(fmt.Sprintf("Uninstall error: %v", err))
			return err
		}
		a.log(fmt.Sprintf("Cleanly uninstalled %s (files, symlinks, desktop entry, desktop shortcut, and icons removed)", appName))
		return nil
	}

	return fmt.Errorf("unknown source or manifest store unavailable")
}

// SearchPackages searches across system repos and Flatpak
func (a *App) SearchPackages(query string) ([]models.PackageResult, error) {
	a.log(fmt.Sprintf("Searching for '%s'...", query))
	return a.packageManager.SearchPackages(query)
}

// InstallSystemPackage installs a repository package
func (a *App) InstallSystemPackage(pkgName string, backend string) (string, error) {
	a.log(fmt.Sprintf("Triggering installation for %s via %s...", pkgName, backend))
	out, err := a.packageManager.InstallPackage(pkgName, backend)
	if err != nil {
		a.log(fmt.Sprintf("Error: %v", err))
		return out, err
	}
	a.log(fmt.Sprintf("Success: %s installed!", pkgName))

	// Automatically create desktop shortcut on ~/Desktop if available
	if desktopFile := findPackageDesktopFile(pkgName); desktopFile != "" {
		if shortcut := createDesktopShortcutFromFile(desktopFile, pkgName); shortcut != "" {
			a.log(fmt.Sprintf("Desktop icon created for %s: %s", pkgName, shortcut))
		}
	}

	return out, nil
}

// LaunchApp launches the executable or desktop entry cleanly in a detached session
func (a *App) LaunchApp(appName string) error {
	a.log(fmt.Sprintf("Launching %s...", appName))

	// 1. Look up in manifest (case-insensitive match by Name or DisplayName)
	if a.manifestStore != nil {
		apps, err := a.manifestStore.ListInstalled()
		if err == nil {
			for _, app := range apps {
				if strings.EqualFold(app.Name, appName) || strings.EqualFold(app.DisplayName, appName) {
					execPath := ""
					if fileExists(app.ExecutablePath) {
						execPath = app.ExecutablePath
					} else {
						for _, sym := range app.Symlinks {
							if resolved, rErr := filepath.EvalSymlinks(sym); rErr == nil && fileExists(resolved) {
								execPath = resolved
								break
							}
							if fileExists(sym) {
								execPath = sym
								break
							}
						}
					}

					workDir := app.InstallDir
					if execPath != "" {
						workDir = filepath.Dir(execPath)
						_ = os.Chmod(execPath, 0755)
						err := launchCommandDetached(execPath, workDir, nil)
						if err != nil && strings.HasSuffix(strings.ToLower(execPath), ".appimage") {
							// Retry AppImage without FUSE if FUSE is missing or blocked
							err = launchCommandDetached(execPath, workDir, []string{"APPIMAGE_EXTRACT_AND_RUN=1"})
						}
						if err == nil {
							return nil
						}
						a.log(fmt.Sprintf("Direct launch failed (%v), trying desktop launcher fallback...", err))
					}

					// Fallback to .desktop launcher via gio / gtk-launch
					desktopPath := app.DesktopEntry
					if !fileExists(desktopPath) {
						home, _ := os.UserHomeDir()
						desktopPath = filepath.Join(home, ".local", "share", "applications", app.Name+".desktop")
					}
					if fileExists(desktopPath) {
						if err := launchDesktopFile(desktopPath); err == nil {
							return nil
						}
					}

					if execPath == "" {
						return fmt.Errorf("executable not found for %s", appName)
					}
					return fmt.Errorf("failed to launch %s", appName)
				}
			}
		}
	}

	// 2. Check system/Flatpak desktop file
	if desktopFile := findPackageDesktopFile(appName); desktopFile != "" {
		if err := launchDesktopFile(desktopFile); err == nil {
			return nil
		}
	}

	// 3. Flatpak fallback if appName is a Flatpak ID (e.g. org.videolan.VLC)
	if a.systemInfo.HasFlatpak && strings.Count(appName, ".") >= 2 {
		if _, err := exec.LookPath("flatpak"); err == nil {
			return launchCommandDetached("flatpak", "", nil, "run", appName)
		}
	}

	// 4. Fallback to PATH lookup
	if binPath, err := exec.LookPath(appName); err == nil {
		return launchCommandDetached(binPath, "", nil)
	}

	return fmt.Errorf("could not locate executable or desktop launcher for %s", appName)
}

// OpenAppDirectory opens the application folder in the system file manager
func (a *App) OpenAppDirectory(appName string) error {
	if a.manifestStore != nil {
		apps, err := a.manifestStore.ListInstalled()
		if err == nil {
			for _, app := range apps {
				if app.Name == appName && app.InstallDir != "" {
					return exec.Command("xdg-open", app.InstallDir).Start()
				}
			}
		}
	}
	home, _ := os.UserHomeDir()
	return exec.Command("xdg-open", filepath.Join(home, ".local", "share", "lpm", "apps")).Start()
}

// CleanCache clears downloaded archive cache and returns stats
func (a *App) CleanCache() (map[string]interface{}, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	cacheDir := filepath.Join(home, ".cache", "lpm", "downloads")
	_ = os.RemoveAll(cacheDir)
	_ = os.MkdirAll(cacheDir, 0755)

	a.log("Cache directory cleared.")
	return map[string]interface{}{
		"success": true,
		"message": "Downloads cache cleaned successfully",
	}, nil
}

// CreateOmnipackDesktopIcon creates desktop entries and desktop shortcuts for Omnipack itself
func (a *App) CreateOmnipackDesktopIcon() (map[string]interface{}, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	// 1. Locate Omnipack executable (prefer AppImage path if running inside AppImage)
	execPath := ""
	if appImageEnv := os.Getenv("APPIMAGE"); appImageEnv != "" && fileExists(appImageEnv) {
		execPath = appImageEnv
	} else if binPath := filepath.Join(home, ".local", "bin", "omnipack"); fileExists(binPath) {
		execPath = binPath
	} else if currentExec, err := os.Executable(); err == nil && currentExec != "" {
		execPath = currentExec
	} else if fallback := "/home/viking/codes/linux_package_manager/build/bin/omnipack"; fileExists(fallback) {
		execPath = fallback
	} else {
		execPath = "omnipack"
	}

	// 2. Locate Omnipack icon
	iconPath := ""
	candidates := []string{
		filepath.Join(home, ".local", "share", "icons", "hicolor", "256x256", "apps", "omnipack.png"),
		filepath.Join(home, ".local", "share", "pixmaps", "omnipack.png"),
		"/home/viking/codes/linux_package_manager/dist/icons/omnipack.png",
		"/home/viking/codes/linux_package_manager/build/appicon.png",
		"/usr/share/icons/hicolor/256x256/apps/omnipack.png",
		"/usr/share/pixmaps/omnipack.png",
	}
	for _, c := range candidates {
		if fileExists(c) {
			iconPath = c
			break
		}
	}
	if iconPath == "" {
		iconPath = "omnipack"
	}

	// Try installing icon to user directories if writable
	if iconPath != "omnipack" && iconPath != "" {
		hicolorDir := filepath.Join(home, ".local", "share", "icons", "hicolor", "256x256", "apps")
		pixmapsDir := filepath.Join(home, ".local", "share", "pixmaps")
		_ = os.MkdirAll(hicolorDir, 0755)
		_ = os.MkdirAll(pixmapsDir, 0755)

		destHicolor := filepath.Join(hicolorDir, "omnipack.png")
		destPixmap := filepath.Join(pixmapsDir, "omnipack.png")
		if copyErr := copyAppFile(iconPath, destHicolor); copyErr == nil {
			_ = os.Chmod(destHicolor, 0644)
			iconPath = destHicolor
		}
		if copyErr := copyAppFile(iconPath, destPixmap); copyErr == nil {
			_ = os.Chmod(destPixmap, 0644)
		}
	}

	// 3. Desktop entry content
	workDirLine := ""
	if filepath.IsAbs(execPath) {
		workDirLine = fmt.Sprintf("Path=%s\n", filepath.Dir(execPath))
	}
	desktopContent := fmt.Sprintf(`[Desktop Entry]
Version=1.0
Type=Application
Name=Omnipack
GenericName=Universal Linux App Manager
Comment=Install, manage, and remove applications from URLs, archives, AppImages, and system repositories
Exec=%s %%U
%sIcon=%s
Terminal=false
Categories=System;PackageManager;Utility;
Keywords=package;manager;install;apt;pacman;flatpak;appimage;archive;
StartupNotify=true
StartupWMClass=omnipack
MimeType=application/x-tar;application/zip;application/x-bzip2;application/x-xz;application/vnd.appimage;
`, formatDesktopExec(execPath), workDirLine, iconPath)

	// 4. Install application launcher ~/.local/share/applications/omnipack.desktop
	appsDir := filepath.Join(home, ".local", "share", "applications")
	_ = os.MkdirAll(appsDir, 0755)
	appLauncherPath := filepath.Join(appsDir, "omnipack.desktop")
	_ = os.WriteFile(appLauncherPath, []byte(desktopContent), 0644)

	// 5. Install Desktop Shortcut on ~/Desktop/omnipack.desktop
	desktopDir := getDesktopDir()
	desktopShortcutPath := ""
	if desktopDir != "" {
		_ = os.MkdirAll(desktopDir, 0755)
		desktopShortcutPath = filepath.Join(desktopDir, "omnipack.desktop")
		_ = os.WriteFile(desktopShortcutPath, []byte(desktopContent), 0755)
		_ = os.Chmod(desktopShortcutPath, 0755)
		_ = exec.Command("gio", "set", desktopShortcutPath, "metadata::trusted", "true").Run()
	}

	// 6. Refresh caches
	_ = exec.Command("update-desktop-database", appsDir).Run()
	hicolorRoot := filepath.Join(home, ".local", "share", "icons", "hicolor")
	_ = exec.Command("gtk-update-icon-cache", "-f", "-t", hicolorRoot).Run()

	a.log(fmt.Sprintf("Created Omnipack desktop icon: launcher=%s, desktop=%s", appLauncherPath, desktopShortcutPath))

	return map[string]interface{}{
		"success":         true,
		"launcher":        appLauncherPath,
		"desktopShortcut": desktopShortcutPath,
		"message":         "Omnipack desktop icon created successfully",
	}, nil
}

// CreateAppDesktopIcon creates or refreshes the Desktop shortcut for any installed application
func (a *App) CreateAppDesktopIcon(appName string) (map[string]interface{}, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	desktopDir := getDesktopDir()
	if desktopDir == "" {
		return nil, fmt.Errorf("desktop directory not found")
	}

	// 1. Check direct apps from manifest store
	if a.manifestStore != nil {
		apps, err := a.manifestStore.ListInstalled()
		if err == nil {
			for _, app := range apps {
				if strings.EqualFold(app.Name, appName) || strings.EqualFold(app.DisplayName, appName) {
					sourceDesktop := app.DesktopEntry
					if sourceDesktop == "" || !fileExists(sourceDesktop) {
						sourceDesktop = filepath.Join(home, ".local", "share", "applications", app.Name+".desktop")
					}
					if fileExists(sourceDesktop) {
						dest := filepath.Join(desktopDir, app.Name+".desktop")
						if err := copyAppFile(sourceDesktop, dest); err == nil {
							_ = os.Chmod(dest, 0755)
							_ = exec.Command("gio", "set", dest, "metadata::trusted", "true").Run()
							app.DesktopShortcut = dest
							_ = a.manifestStore.SaveApp(app)
							return map[string]interface{}{
								"success": true,
								"path":    dest,
								"message": fmt.Sprintf("Desktop shortcut created for %s", app.DisplayName),
							}, nil
						}
					}
				}
			}
		}
	}

	// 2. Search system/flatpak desktop files
	sysDesktop := findPackageDesktopFile(appName)
	if sysDesktop != "" && fileExists(sysDesktop) {
		cleanName := strings.ToLower(appName)
		dest := filepath.Join(desktopDir, cleanName+".desktop")
		if err := copyAppFile(sysDesktop, dest); err == nil {
			_ = os.Chmod(dest, 0755)
			_ = exec.Command("gio", "set", dest, "metadata::trusted", "true").Run()
			return map[string]interface{}{
				"success": true,
				"path":    dest,
				"message": fmt.Sprintf("Desktop shortcut created for %s", appName),
			}, nil
		}
	}

	return nil, fmt.Errorf("no desktop entry found for application %s", appName)
}

func fileExists(p string) bool {
	if p == "" {
		return false
	}
	stat, err := os.Stat(p)
	return err == nil && !stat.IsDir()
}

func copyAppFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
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

func findPackageDesktopFile(pkgName string) string {
	home, _ := os.UserHomeDir()
	var searchDirs []string
	if home != "" {
		searchDirs = append(searchDirs,
			filepath.Join(home, ".local", "share", "applications"),
			filepath.Join(home, ".local", "share", "flatpak", "exports", "share", "applications"),
		)
	}
	searchDirs = append(searchDirs,
		"/var/lib/flatpak/exports/share/applications",
		"/usr/share/applications",
		"/usr/local/share/applications",
	)

	lower := strings.ToLower(pkgName)
	for _, dir := range searchDirs {
		matches, _ := filepath.Glob(filepath.Join(dir, "*.desktop"))
		for _, m := range matches {
			base := strings.ToLower(filepath.Base(m))
			if base == lower+".desktop" || strings.Contains(base, lower) {
				return m
			}
		}
	}
	return ""
}

func createDesktopShortcutFromFile(sourceDesktopFile, targetName string) string {
	desktopDir := getDesktopDir()
	if desktopDir == "" {
		return ""
	}

	destPath := filepath.Join(desktopDir, targetName+".desktop")
	data, err := os.ReadFile(sourceDesktopFile)
	if err != nil {
		return ""
	}

	_ = os.WriteFile(destPath, data, 0755)
	_ = os.Chmod(destPath, 0755)
	_ = exec.Command("gio", "set", destPath, "metadata::trusted", "true").Run()
	return destPath
}

func formatDesktopExec(execPath string) string {
	needsQuote := strings.ContainsAny(execPath, " \t\n\"'\\><~|&;$*?#()`")
	if !needsQuote {
		return execPath
	}
	replacer := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "`", "\\`")
	return `"` + replacer.Replace(execPath) + `"`
}

func launchDesktopFile(desktopPath string) error {
	if _, err := exec.LookPath("gio"); err == nil {
		if err := launchCommandDetached("gio", "", nil, "launch", desktopPath); err == nil {
			return nil
		}
	}
	if _, err := exec.LookPath("gtk-launch"); err == nil {
		return launchCommandDetached("gtk-launch", "", nil, filepath.Base(desktopPath))
	}
	return fmt.Errorf("neither gio nor gtk-launch is available")
}

func launchCommandDetached(bin string, workDir string, extraEnv []string, args ...string) error {
	cmd := exec.Command(bin, args...)
	if workDir != "" {
		if st, err := os.Stat(workDir); err == nil && st.IsDir() {
			cmd.Dir = workDir
		}
	}
	cmd.Env = sanitizedLaunchEnv(extraEnv)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	home, _ := os.UserHomeDir()
	logPath := ""
	var logFile *os.File
	if home != "" {
		cacheDir := filepath.Join(home, ".cache", "lpm")
		_ = os.MkdirAll(cacheDir, 0755)
		logPath = filepath.Join(cacheDir, "launch.log")
		if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644); err == nil {
			logFile = f
			cmd.Stdout = f
			cmd.Stderr = f
		}
	}

	if err := cmd.Start(); err != nil {
		if logFile != nil {
			_ = logFile.Close()
		}
		return err
	}
	if logFile != nil {
		_ = logFile.Close()
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case err := <-done:
		if err != nil {
			snippet := readLastLogLines(logPath, 5)
			if snippet != "" {
				return fmt.Errorf("%v: %s", err, snippet)
			}
			return err
		}
		return nil
	case <-time.After(300 * time.Millisecond):
		return nil
	}
}

func sanitizedLaunchEnv(extraEnv []string) []string {
	appDir := os.Getenv("APPDIR")
	var env []string

	for _, kv := range os.Environ() {
		key, val, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		// Strip AppImage runtime variables from Omnipack so launched apps run cleanly
		switch key {
		case "APPIMAGE", "APPDIR", "ARGV0", "OWD":
			continue
		case "LD_LIBRARY_PATH", "PATH":
			if appDir != "" {
				parts := strings.Split(val, string(os.PathListSeparator))
				var kept []string
				for _, p := range parts {
					if p != "" && !strings.HasPrefix(p, appDir) {
						kept = append(kept, p)
					}
				}
				val = strings.Join(kept, string(os.PathListSeparator))
			}
		}
		env = append(env, key+"="+val)
	}

	env = append(env, extraEnv...)
	return env
}

func readLastLogLines(path string, maxLines int) string {
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 0 {
		return ""
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return strings.TrimSpace(strings.Join(lines, " | "))
}
