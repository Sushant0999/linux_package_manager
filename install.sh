#!/usr/bin/env bash
# ==============================================================================
# Omnipack — Universal One-Line Installer & Uninstaller
# Usage:
#   Install:   curl -fsSL https://raw.githubusercontent.com/.../install.sh | bash
#              or: bash install.sh [--version v1.0.0] [--prefix /usr/local] [--system]
#   Uninstall: bash install.sh --uninstall [--purge]
# ==============================================================================
set -euo pipefail

PKGNAME="omnipack"
REPO="${REPO:-Sushant0999/linux_package_manager}"
VERSION="${VERSION:-latest}"
PREFIX="${PREFIX:-$HOME/.local}"
BINDIR="$PREFIX/bin"
ICONDIR="$PREFIX/share/icons/hicolor/256x256/apps"
PIXMAPDIR="$PREFIX/share/pixmaps"
DESKTOPDIR="$PREFIX/share/applications"
ACTION="install"
PURGE=false
CREATE_DESKTOP_ICON=auto
LOCAL_MODE=false
TMPDIR="$(mktemp -d)"

# Colours
RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'
BLUE='\033[0;34m'; BOLD='\033[1m'; RESET='\033[0m'

info()    { echo -e "${BLUE}==>${RESET} ${BOLD}$*${RESET}"; }
success() { echo -e "${GREEN}✓${RESET} $*"; }
warn()    { echo -e "${YELLOW}⚠${RESET} $*"; }
die()     { echo -e "${RED}✕ ERROR:${RESET} $*" >&2; exit 1; }

cleanup() { rm -rf "$TMPDIR"; }
trap cleanup EXIT

# Resolve user desktop directory
get_desktop_dir() {
    local d=""
    if command -v xdg-user-dir &>/dev/null; then
        d="$(xdg-user-dir DESKTOP 2>/dev/null || true)"
    fi
    if [[ -z "$d" || "$d" == "$HOME" ]]; then
        d="$HOME/Desktop"
    fi
    echo "$d"
}

# Parse arguments
while [[ $# -gt 0 ]]; do
    case "$1" in
        --version) VERSION="$2"; shift 2 ;;
        --prefix)
            PREFIX="$2"
            BINDIR="$PREFIX/bin"
            ICONDIR="$PREFIX/share/icons/hicolor/256x256/apps"
            PIXMAPDIR="$PREFIX/share/pixmaps"
            DESKTOPDIR="$PREFIX/share/applications"
            shift 2 ;;
        --system)
            PREFIX="/usr/local"
            BINDIR="$PREFIX/bin"
            ICONDIR="/usr/share/icons/hicolor/256x256/apps"
            PIXMAPDIR="/usr/share/pixmaps"
            DESKTOPDIR="/usr/share/applications"
            shift ;;
        --local)
            LOCAL_MODE=true; shift ;;
        --desktop)
            CREATE_DESKTOP_ICON=true; shift ;;
        --no-desktop)
            CREATE_DESKTOP_ICON=false; shift ;;
        -u|--uninstall|uninstall)
            ACTION="uninstall"; shift ;;
        --purge)
            PURGE=true; shift ;;
        -h|--help)
            echo "Omnipack Installer & Uninstaller"
            echo ""
            echo "Usage: install.sh [OPTIONS]"
            echo ""
            echo "Options:"
            echo "  --version <vX.Y.Z>   Install specific version (default: latest)"
            echo "  --prefix <dir>       Install prefix (default: \$HOME/.local)"
            echo "  --system             Install system-wide (/usr/local and /usr/share)"
            echo "  --local              Install from local directory without downloading"
            echo "  --desktop            Create a shortcut icon on ~/Desktop"
            echo "  --no-desktop         Do not create a shortcut icon on ~/Desktop"
            echo "  -u, --uninstall      Cleanly uninstall Omnipack from the system"
            echo "  --purge              When uninstalling, also remove configuration & cache data"
            echo "  -h, --help           Show this help message"
            exit 0 ;;
        *) echo "Unknown option: $1"; exit 1 ;;
    esac
done

# ------------------------------------------------------------------------------
# UNINSTALL LOGIC
# ------------------------------------------------------------------------------
if [[ "$ACTION" == "uninstall" ]]; then
    echo ""
    echo -e "${BOLD}  ╔═══════════════════════════════════╗${RESET}"
    echo -e "${BOLD}  ║     Omnipack Uninstaller v1.0     ║${RESET}"
    echo -e "${BOLD}  ╚═══════════════════════════════════╝${RESET}"
    echo ""

    info "Uninstalling $PKGNAME from $PREFIX..."

    # 1. Remove binary (including symlinks)
    if [[ -e "$BINDIR/$PKGNAME" || -L "$BINDIR/$PKGNAME" ]]; then
        rm -f "$BINDIR/$PKGNAME"
        success "Removed binary: $BINDIR/$PKGNAME"
    fi

    # 2. Remove desktop launcher
    if [[ -e "$DESKTOPDIR/$PKGNAME.desktop" || -L "$DESKTOPDIR/$PKGNAME.desktop" ]]; then
        rm -f "$DESKTOPDIR/$PKGNAME.desktop"
        success "Removed application launcher: $DESKTOPDIR/$PKGNAME.desktop"
    fi

    # 3. Remove Desktop shortcut
    DESKTOP_DIR="$(get_desktop_dir)"
    if [[ -e "$DESKTOP_DIR/$PKGNAME.desktop" || -L "$DESKTOP_DIR/$PKGNAME.desktop" ]]; then
        rm -f "$DESKTOP_DIR/$PKGNAME.desktop"
        success "Removed desktop shortcut: $DESKTOP_DIR/$PKGNAME.desktop"
    fi

    # 4. Remove icons
    if [[ -e "$ICONDIR/$PKGNAME.png" || -L "$ICONDIR/$PKGNAME.png" ]]; then
        rm -f "$ICONDIR/$PKGNAME.png"
        success "Removed icon: $ICONDIR/$PKGNAME.png"
    fi
    if [[ -e "$PIXMAPDIR/$PKGNAME.png" || -L "$PIXMAPDIR/$PKGNAME.png" ]]; then
        rm -f "$PIXMAPDIR/$PKGNAME.png"
        success "Removed pixmap: $PIXMAPDIR/$PKGNAME.png"
    fi

    # 5. Purge app data and cache if requested
    if [[ "$PURGE" == true ]]; then
        info "Purging Omnipack data and downloads cache..."
        rm -rf "$HOME/.local/share/lpm"
        rm -rf "$HOME/.cache/lpm"
        success "Purged data in ~/.local/share/lpm and ~/.cache/lpm"
    fi

    # 6. Refresh desktop & icon caches
    command -v update-desktop-database &>/dev/null && \
        update-desktop-database "$DESKTOPDIR" 2>/dev/null || true
    HICOLOR_BASE="${ICONDIR%/256x256/apps}"
    if [[ -d "$HICOLOR_BASE" ]]; then
        command -v gtk-update-icon-cache &>/dev/null && \
            gtk-update-icon-cache -f -t "$HICOLOR_BASE" 2>/dev/null || true
    fi

    echo ""
    echo -e "${GREEN}${BOLD}✓ Omnipack uninstalled cleanly!${RESET}"
    exit 0
fi

# ------------------------------------------------------------------------------
# INSTALL LOGIC
# ------------------------------------------------------------------------------
echo ""
echo -e "${BOLD}  ╔═══════════════════════════════════╗${RESET}"
echo -e "${BOLD}  ║      Omnipack Installer v1.0      ║${RESET}"
echo -e "${BOLD}  ╚═══════════════════════════════════╝${RESET}"
echo ""

# --- Detect OS and architecture ---
OS="$(uname -s)"
ARCH="$(uname -m)"
[[ "$OS" != "Linux" ]] && die "Omnipack only supports Linux."

case "$ARCH" in
    x86_64)  ARCH_SLUG="x86_64" ;;
    aarch64) ARCH_SLUG="aarch64" ;;
    *) die "Unsupported architecture: $ARCH" ;;
esac

info "Detected: Linux $ARCH_SLUG"

# --- Check system dependencies ---
info "Checking dependencies..."
MISSING=()
for dep in webkit2gtk gtk3; do
    if command -v pkg-config &>/dev/null; then
        if ! pkg-config --exists "webkit2gtk-4.1" 2>/dev/null && \
           ! pkg-config --exists "webkit2gtk-4.0" 2>/dev/null; then
            MISSING+=("webkit2gtk")
            break
        fi
    fi
done

if [[ ${#MISSING[@]} -gt 0 ]]; then
    warn "Missing system dependencies: ${MISSING[*]}"
    warn "Install them with your package manager:"
    echo "  Arch:   sudo pacman -S webkit2gtk-4.1"
    echo "  Debian: sudo apt install libwebkit2gtk-4.1-0"
    echo "  Fedora: sudo dnf install webkit2gtk4.1"
    echo ""
fi

# --- Check for local source/binary installation ---
LOCAL_BINARY=""
LOCAL_DESKTOP=""
LOCAL_ICON=""

if [[ -f "./build/bin/$PKGNAME" ]]; then
    LOCAL_BINARY="./build/bin/$PKGNAME"
elif [[ -f "./$PKGNAME" ]]; then
    LOCAL_BINARY="./$PKGNAME"
fi

if [[ -f "./dist/$PKGNAME.desktop" ]]; then
    LOCAL_DESKTOP="./dist/$PKGNAME.desktop"
elif [[ -f "./$PKGNAME.desktop" ]]; then
    LOCAL_DESKTOP="./$PKGNAME.desktop"
fi

if [[ -f "./dist/icons/$PKGNAME.png" ]]; then
    LOCAL_ICON="./dist/icons/$PKGNAME.png"
elif [[ -f "./$PKGNAME.png" ]]; then
    LOCAL_ICON="./$PKGNAME.png"
fi

USE_LOCAL=false
if [[ "$LOCAL_MODE" == true ]]; then
    USE_LOCAL=true
elif [[ -n "$LOCAL_BINARY" && -n "$LOCAL_DESKTOP" && -n "$LOCAL_ICON" ]]; then
    USE_LOCAL=true
    info "Found local Omnipack files; installing directly from current repository."
fi

if [[ "$USE_LOCAL" == true ]]; then
    [[ -z "$LOCAL_BINARY" ]] && die "Local binary not found. Build it first with 'make build'."
    mkdir -p "$TMPDIR"
    cp "$LOCAL_BINARY" "$TMPDIR/$PKGNAME"
    [[ -n "$LOCAL_DESKTOP" ]] && cp "$LOCAL_DESKTOP" "$TMPDIR/$PKGNAME.desktop"
    [[ -n "$LOCAL_ICON" ]] && cp "$LOCAL_ICON" "$TMPDIR/$PKGNAME.png"
else
    # --- Resolve version from GitHub ---
    if [[ "$VERSION" == "latest" ]]; then
        info "Fetching latest release from GitHub..."
        if command -v curl &>/dev/null; then
            VERSION=$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" \
                | grep '"tag_name"' | sed 's/.*"tag_name": *"\(.*\)".*/\1/' || true)
        elif command -v wget &>/dev/null; then
            VERSION=$(wget -qO- "https://api.github.com/repos/$REPO/releases/latest" \
                | grep '"tag_name"' | sed 's/.*"tag_name": *"\(.*\)".*/\1/' || true)
        fi
        [[ -z "$VERSION" ]] && VERSION="v1.0.2"
    fi

    VERSION_CLEAN="${VERSION#v}"
    info "Installing $PKGNAME $VERSION..."

    # --- Download binary archive ---
    DOWNLOAD_URL="https://github.com/$REPO/releases/download/$VERSION/${PKGNAME}-${VERSION_CLEAN}-linux-${ARCH_SLUG}.tar.gz"
    ARCHIVE="$TMPDIR/$PKGNAME.tar.gz"

    info "Downloading from: $DOWNLOAD_URL"
    if command -v curl &>/dev/null; then
        curl -fsSL --progress-bar "$DOWNLOAD_URL" -o "$ARCHIVE" || die "Download failed."
    else
        wget -q --show-progress "$DOWNLOAD_URL" -o "$ARCHIVE" || die "Download failed."
    fi

    # --- Extract ---
    info "Extracting..."
    tar -xzf "$ARCHIVE" -C "$TMPDIR"
fi

# --- Install binary ---
mkdir -p "$BINDIR"
BINARY=$(find "$TMPDIR" -type f -name "$PKGNAME" | head -1)
[[ -z "$BINARY" ]] && die "Binary not found in archive."
install -m755 "$BINARY" "$BINDIR/$PKGNAME"
success "Binary installed: $BINDIR/$PKGNAME"

# --- Install icon ---
mkdir -p "$ICONDIR" "$PIXMAPDIR"
ICON=$(find "$TMPDIR" -name "*.png" | head -1)
if [[ -n "$ICON" ]]; then
    install -m644 "$ICON" "$ICONDIR/$PKGNAME.png"
    install -m644 "$ICON" "$PIXMAPDIR/$PKGNAME.png"
    success "Icon installed: $ICONDIR/$PKGNAME.png & $PIXMAPDIR/$PKGNAME.png"
fi

# --- Install .desktop launcher ---
mkdir -p "$DESKTOPDIR"
DESKTOP=$(find "$TMPDIR" -name "*.desktop" | head -1)
if [[ -n "$DESKTOP" ]]; then
    # Update Exec and Icon paths to point to installed files
    sed -e "s|^Exec=.*|Exec=$BINDIR/$PKGNAME|g" \
        -e "s|^Icon=.*|Icon=$ICONDIR/$PKGNAME.png|g" \
        "$DESKTOP" > "$DESKTOPDIR/$PKGNAME.desktop"
    chmod 644 "$DESKTOPDIR/$PKGNAME.desktop"
    success "Launcher installed: $DESKTOPDIR/$PKGNAME.desktop"
fi

# --- Install Desktop icon on user Desktop folder ---
DESKTOP_DIR="$(get_desktop_dir)"
SHOULD_CREATE_DESKTOP=false
if [[ "$CREATE_DESKTOP_ICON" == "true" ]]; then
    SHOULD_CREATE_DESKTOP=true
elif [[ "$CREATE_DESKTOP_ICON" == "auto" && -d "$DESKTOP_DIR" ]]; then
    SHOULD_CREATE_DESKTOP=true
fi

if [[ "$SHOULD_CREATE_DESKTOP" == true && -f "$DESKTOPDIR/$PKGNAME.desktop" ]]; then
    mkdir -p "$DESKTOP_DIR"
    cp "$DESKTOPDIR/$PKGNAME.desktop" "$DESKTOP_DIR/$PKGNAME.desktop"
    chmod +x "$DESKTOP_DIR/$PKGNAME.desktop"
    # Mark trusted on GNOME / KDE if gio exists
    command -v gio &>/dev/null && gio set "$DESKTOP_DIR/$PKGNAME.desktop" metadata::trusted true 2>/dev/null || true
    success "Desktop icon created: $DESKTOP_DIR/$PKGNAME.desktop"
fi

# Refresh desktop database & icon cache
command -v update-desktop-database &>/dev/null && \
    update-desktop-database "$DESKTOPDIR" 2>/dev/null || true
if [[ "$PREFIX" == "/usr/local" || "$PREFIX" == "/usr" ]]; then
    command -v gtk-update-icon-cache &>/dev/null && \
        gtk-update-icon-cache -f -t /usr/share/icons/hicolor 2>/dev/null || true
else
    command -v gtk-update-icon-cache &>/dev/null && \
        gtk-update-icon-cache -f -t "$HOME/.local/share/icons/hicolor" 2>/dev/null || true
fi

# --- Check if BINDIR is on PATH ---
echo ""
if [[ ":$PATH:" != *":$BINDIR:"* ]]; then
    warn "$BINDIR is not in your PATH."
    echo ""
    echo "  Add it by appending to your shell config:"
    echo -e "  ${BOLD}echo 'export PATH=\"\$HOME/.local/bin:\$PATH\"' >> ~/.bashrc && source ~/.bashrc${RESET}"
    echo ""
fi

echo -e "${GREEN}${BOLD}✓ Omnipack ${VERSION:-1.0.0} installed successfully!${RESET}"
echo ""
echo "  Launch from terminal: omnipack"
echo "  Or find 'Omnipack' in your application menu or Desktop."
echo ""
