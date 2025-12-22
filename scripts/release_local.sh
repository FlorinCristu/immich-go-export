#!/bin/bash
set -e

# Project configuration
DIST_DIR="dist"

echo "========================================"
echo "    immich-go Local Release Pipeline"
echo "========================================"

# Function to check command availability
check_command() {
    if ! command -v "$1" &> /dev/null; then
        echo "Error: '$1' is required but not installed."
        return 1
    fi
}

# 1. Check for Go
echo "[1/4] Checking dependencies..."
check_command go || exit 1

# 2. Check for Goreleaser
if ! command -v goreleaser &> /dev/null; then
    echo " > goreleaser not found. Installing..."
    go install github.com/goreleaser/goreleaser/v2@latest
fi
echo " > goreleaser is ready."

# 3. Clean previous build
echo "[2/4] Cleaning previous builds..."
rm -rf "$DIST_DIR"
echo " > Cleaned $DIST_DIR/"

# 4. Build Release Snapshot
echo "[3/4] Building release artifacts..."
# Run goreleaser with snapshot flag to skip git tag requirements and publishing
$(go env GOPATH)/bin/goreleaser release --snapshot --clean

echo "========================================"
echo "   Release Build Complete!"
echo "========================================"
echo ""
echo "Assets are available in: $DIST_DIR/"
echo ""
echo "Files to upload to GitHub Release:"
echo " - $DIST_DIR/checksums.txt"
echo " - $DIST_DIR/*.tar.gz"
echo " - $DIST_DIR/*.zip"
echo ""
