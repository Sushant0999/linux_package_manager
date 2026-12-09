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
		{"My App", "something.tar.gz", "my-app"},
		{"", "Antigravity IDE.tar.gz", "antigravity-ide"},
		{"", "postman-linux-x64.tar.gz", "postman"},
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
	if got := formatDisplayName("antigravity-ide"); got != "Antigravity Ide" {
		t.Errorf("formatDisplayName(antigravity-ide) = %q; want Antigravity Ide", got)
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

	// Test quoting spaces, stripping DBusActivatable/NoDisplay, and preserving Desktop Action order
	actionDesktop := `[Desktop Entry]
Name=Antigravity IDE
Exec=antigravity
DBusActivatable=true
NoDisplay=true
Type=Application

[Desktop Action new-window]
Name=New Window
Exec=antigravity --new-window
`
	srcAction := filepath.Join(tmpDir, "action.desktop")
	if err := os.WriteFile(srcAction, []byte(actionDesktop), 0644); err != nil {
		t.Fatal(err)
	}

	outAction := filepath.Join(tmpDir, "action_out.desktop")
	execWithSpaces := "/home/user/.local/share/lpm/apps/antigravity-ide/Antigravity IDE/bin/antigravity-ide"
	workDirSpaces := "/home/user/.local/share/lpm/apps/antigravity-ide/Antigravity IDE/bin"
	if err := updateDesktopEntry(srcAction, outAction, execWithSpaces, "/tmp/icon.png", "antigravity-ide", workDirSpaces); err != nil {
		t.Fatalf("updateDesktopEntry failed: %v", err)
	}

	actionBytes, err := os.ReadFile(outAction)
	if err != nil {
		t.Fatal(err)
	}
	actionStr := string(actionBytes)
	if strings.Contains(actionStr, "DBusActivatable") {
		t.Errorf("Expected DBusActivatable to be removed, got:\n%s", actionStr)
	}
	if strings.Contains(actionStr, "NoDisplay") {
		t.Errorf("Expected NoDisplay to be removed, got:\n%s", actionStr)
	}
	if !strings.Contains(actionStr, `Exec="`+execWithSpaces+`" %U`) {
		t.Errorf("Expected quoted Exec path, got:\n%s", actionStr)
	}
	if strings.Index(actionStr, "Path="+workDirSpaces) > strings.Index(actionStr, "[Desktop Action new-window]") {
		t.Errorf("Expected Path= to be inserted inside [Desktop Entry] before [Desktop Action], got:\n%s", actionStr)
	}
}

func TestPickBestExecutable(t *testing.T) {
	root := "/tmp/apps/idea-2026.3.1"
	candidates := []string{
		root + "/idea-IU/bin/format.sh",
		root + "/idea-IU/bin/fsnotifier",
		root + "/idea-IU/bin/idea",
		root + "/idea-IU/bin/idea.sh",
		root + "/idea-IU/bin/restarter",
	}

	got := pickBestExecutable(candidates, "idea-2026.3.1", "", root)
	if got != root+"/idea-IU/bin/idea" {
		t.Errorf("pickBestExecutable got %q; want %q", got, root+"/idea-IU/bin/idea")
	}

	electronRoot := "/tmp/apps/my-electron"
	electronCands := []string{
		electronRoot + "/chrome-sandbox",
		electronRoot + "/chrome_crashpad_handler",
		electronRoot + "/resources/app/node_modules/.bin/helper",
		electronRoot + "/my-electron",
	}
	gotElectron := pickBestExecutable(electronCands, "my-electron", "", electronRoot)
	if gotElectron != electronRoot+"/my-electron" {
		t.Errorf("pickBestExecutable electron got %q; want %q", gotElectron, electronRoot+"/my-electron")
	}

	multiWordRoot := "/tmp/apps/my-great-app-1.2.3"
	multiWordCands := []string{
		multiWordRoot + "/bin/helper",
		multiWordRoot + "/bin/my-great-app",
	}
	gotMulti := pickBestExecutable(multiWordCands, "my-great-app-1.2.3", "", multiWordRoot)
	if gotMulti != multiWordRoot+"/bin/my-great-app" {
		t.Errorf("pickBestExecutable multi-word got %q; want %q", gotMulti, multiWordRoot+"/bin/my-great-app")
	}
}
