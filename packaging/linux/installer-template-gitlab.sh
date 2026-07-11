#!/bin/sh
set -eu

# Version and platform info - will be replaced by build script
VERSION="{{VERSION}}"
PLATFORM="{{PLATFORM}}"
ARCH="{{ARCH}}"
BINARY_NAME="{{BINARY_NAME}}"

# Default install directory
if test -n "${INSTALL_DIR:-}"; then
    INSTALL_DIR="$INSTALL_DIR"
elif test -n "${1:-}"; then
    INSTALL_DIR="$1"
else
    INSTALL_DIR="/usr/local/bin"
fi

# Convert relative paths to absolute paths before changing directory
if ! echo "$INSTALL_DIR" | grep -q '^/'; then
    INSTALL_DIR="$(realpath "$INSTALL_DIR" 2>/dev/null || echo "$(pwd)/$INSTALL_DIR")"
fi

# GitLab release URL
RELEASE_URL="https://gitsrv.svyazcom.ru/burnes/sqlfab/-/releases/v${VERSION}/downloads/sqlfab_${PLATFORM}_${ARCH}.tar.gz"

echo "[*] Installing sqlfab CLI v${VERSION} for ${PLATFORM}-${ARCH}"
echo "[*] Target directory: ${INSTALL_DIR}"

# Create temp directory
TEMP_DIR=$(mktemp -d)
trap "rm -rf '$TEMP_DIR'" EXIT

echo "[*] Downloading archive from GitLab (gitsrv.svyazcom.ru)..."
if ! wget -q -O "${TEMP_DIR}/archive.tar.gz" "$RELEASE_URL"; then
    echo "[ERROR] Failed to download archive from: $RELEASE_URL"
    echo "[ERROR] Please check if the release exists and try again"
    exit 1
fi

echo "[*] Extracting archive..."
cd "$TEMP_DIR"
if ! tar -xzf archive.tar.gz; then
    echo "[ERROR] Failed to extract archive"
    exit 1
fi

# Check if install.sh exists in the archive
if test -f "install.sh"; then
    echo "[*] Using install.sh from archive"
    chmod +x install.sh
    ./install.sh "$INSTALL_DIR"
else
    echo "[ERROR] install.sh not found in archive"
    echo "[ERROR] Contents of archive:"
    find . -type f | head -10
    exit 1
fi
