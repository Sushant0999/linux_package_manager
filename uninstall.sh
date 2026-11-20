#!/usr/bin/env bash
# ==============================================================================
# Omnipack — Clean Uninstaller
# Usage:
#   bash uninstall.sh
#   bash uninstall.sh --purge   (also removes ~/.local/share/lpm and ~/.cache/lpm)
#   sudo bash uninstall.sh --system
# ==============================================================================
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INSTALL_SCRIPT="$SCRIPT_DIR/install.sh"

if [[ -f "$INSTALL_SCRIPT" ]]; then
    exec bash "$INSTALL_SCRIPT" --uninstall "$@"
else
    # Fallback standalone uninstall
    PKGNAME="omnipack"
    PREFIX="${PREFIX:-$HOME/.local}"
    PURGE=false

    for arg in "$@"; do
        case "$arg" in
            --system) PREFIX="/usr/local" ;;
            --purge)  PURGE=true ;;
        esac
    done

    BINDIR="$PREFIX/bin"
    ICONDIR="$HOME/.local/share/icons/hicolor/256x256/apps"
    PIXMAPDIR="$HOME/.local/share/pixmaps"
    DESKTOPDIR="$HOME/.local/share/applications"

    if [[ "$PREFIX" == "/usr/local" || "$PREFIX" == "/usr" ]]; then
        ICONDIR="/usr/share/icons/hicolor/256x256/apps"
        PIXMAPDIR="/usr/share/pixmaps"
        DESKTOPDIR="/usr/share/applications"
    fi

    echo "==> Uninstalling $PKGNAME..."
    rm -f "$BINDIR/$PKGNAME"
    rm -f "$DESKTOPDIR/$PKGNAME.desktop"
    rm -f "$ICONDIR/$PKGNAME.png"
    rm -f "$PIXMAPDIR/$PKGNAME.png"

    DESKTOP_DIR=""
    command -v xdg-user-dir &>/dev/null && DESKTOP_DIR="$(xdg-user-dir DESKTOP 2>/dev/null || true)"
    [[ -z "$DESKTOP_DIR" ]] && DESKTOP_DIR="$HOME/Desktop"
    rm -f "$DESKTOP_DIR/$PKGNAME.desktop"

    if [[ "$PURGE" == true ]]; then
        rm -rf "$HOME/.local/share/lpm"
        rm -rf "$HOME/.cache/lpm"
        echo "==> Purged configuration and cache in ~/.local/share/lpm and ~/.cache/lpm"
    fi

    command -v update-desktop-database &>/dev/null && update-desktop-database "$DESKTOPDIR" 2>/dev/null || true
    command -v gtk-update-icon-cache &>/dev/null && gtk-update-icon-cache -f -t "$HOME/.local/share/icons/hicolor" 2>/dev/null || true
    echo "✓ Uninstalled $PKGNAME"
fi
