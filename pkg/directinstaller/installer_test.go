package directinstaller

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeAppName(t *testing.T) {
	tests := []struct {
		custom   string
		baseName string
		expected string
	}{
		{"", "neovim-v0.10.0-linux-x86_64.tar.gz", "neovim"},
		{"", "Cursor-0.40.4-x86_64.AppImage", "cursor-0.40.4"},
		{"My App", "something.tar.gz", "my app"},
		{"", "vlc_3.0.21_amd64.deb", "vlc_3.0.21"},
		{"", "package-linux64.zip", "package"},
	}

	for _, tt := range tests {
		got := sanitizeAppName(tt.custom, tt.baseName)
		if got != tt.expected {
			t.Errorf("sanitizeAppName(%q, %q) = %q; want %q", tt.custom, tt.baseName, got, tt.expected)
		}
	}
}

func TestFormatDisplayName(t *testing.T) {
	if got := formatDisplayName("omnipack"); got != "Omnipack" {
		t.Errorf("formatDisplayName(omnipack) = %q; want Omnipack", got)
	}
	if got := formatDisplayName(""); got != "Application" {
		t.Errorf("formatDisplayName(\"\") = %q; want Application", got)
	}
}

func TestPickBestIcon(t *testing.T) {
	icons := []string{
		"/app/share/icons/hicolor/16x16/apps/myapp.png",
		"/app/share/icons/hicolor/256x256/apps/myapp.png",
		"/app/share/pixmaps/other.png",
	}

	best := pickBestIcon(icons, "myapp")
	if !strings.Contains(best, "256x256") {
		t.Errorf("pickBestIcon expected 256x256 icon, got %q", best)
	}

	noMatch := []string{
		"/app/foo.png",
		"/app/logo.png",
	}
	bestLogo := pickBestIcon(noMatch, "myapp")
	if !strings.Contains(bestLogo, "logo") {
		t.Errorf("pickBestIcon expected logo icon, got %q", bestLogo)
	}
}

func TestGenerateAndModifyDesktopEntry(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "desktop_test_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	genPath := filepath.Join(tmpDir, "test.desktop")
	err = generateDesktopEntry(genPath, "myapp", "/usr/bin/myapp", "/path/to/icon.png", "/opt/myapp")
	if err != nil {
		t.Fatalf("generateDesktopEntry failed: %v", err)
	}

	data, err := os.ReadFile(genPath)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)

	if !strings.Contains(content, "Exec=/usr/bin/myapp %U") {
		t.Errorf("Expected Exec line in desktop entry, got:\n%s", content)
	}
	if !strings.Contains(content, "Icon=/path/to/icon.png") {
		t.Errorf("Expected Icon line in desktop entry, got:\n%s", content)
	}
	if !strings.Contains(content, "Path=/opt/myapp") {
		t.Errorf("Expected Path line in desktop entry, got:\n%s", content)
	}
	if !strings.Contains(content, "StartupWMClass=myapp") {
		t.Errorf("Expected StartupWMClass in desktop entry, got:\n%s", content)
	}

	// Now test updating an existing desktop entry that had TryExec and old Exec
	sampleDesktop := `[Desktop Entry]
Name=OldApp
TryExec=/broken/path/oldapp
Exec=oldapp %F
Icon=oldicon
Type=Application
`
	srcDesktop := filepath.Join(tmpDir, "src.desktop")
	if err := os.WriteFile(srcDesktop, []byte(sampleDesktop), 0644); err != nil {
		t.Fatal(err)
	}

	updatedPath := filepath.Join(tmpDir, "updated.desktop")
	err = updateDesktopEntry(srcDesktop, updatedPath, "/new/bin/newapp", "/new/icon.png", "newapp", "/new/dir")
	if err != nil {
		t.Fatalf("updateDesktopEntry failed: %v", err)
	}

	updatedData, err := os.ReadFile(updatedPath)
	if err != nil {
		t.Fatal(err)
	}
	updatedContent := string(updatedData)

	if strings.Contains(updatedContent, "/broken/path/oldapp") {
		t.Errorf("TryExec was not properly updated, got:\n%s", updatedContent)
	}
	if !strings.Contains(updatedContent, "TryExec=/new/bin/newapp") {
		t.Errorf("Expected TryExec=/new/bin/newapp, got:\n%s", updatedContent)
	}
	if !strings.Contains(updatedContent, "Exec=/new/bin/newapp %U") {
		t.Errorf("Expected updated Exec, got:\n%s", updatedContent)
	}
	if !strings.Contains(updatedContent, "Icon=/new/icon.png") {
		t.Errorf("Expected updated Icon, got:\n%s", updatedContent)
	}
	if !strings.Contains(updatedContent, "Path=/new/dir") {
		t.Errorf("Expected Path=/new/dir, got:\n%s", updatedContent)
	}
}
