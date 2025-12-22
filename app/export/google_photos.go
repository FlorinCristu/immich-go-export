package export

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/simulot/immich-go/adapters"
	"github.com/simulot/immich-go/internal/assets"
	"github.com/spf13/cobra"
)

func (ec *ExportCmd) Run(cmd *cobra.Command, adapter adapters.Reader) error {
	ctx := cmd.Context()

	// Create destination directory if it doesn't exist
	if err := os.MkdirAll(ec.Dest, 0755); err != nil {
		return fmt.Errorf("failed to create destination directory: %w", err)
	}

	app := ec.app
	groupChan := adapter.Browse(ctx)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case group, ok := <-groupChan:
			if !ok {
				return ec.writeChecksums()
			}
			if err := ec.handleGroup(ctx, group); err != nil {
				app.Log().Error("Error processing group", "err", err)
			}
		}
	}
}

func (ec *ExportCmd) writeChecksums() error {
	if !ec.CreateChecksums || len(ec.Manifest) == 0 {
		return nil
	}

	manifestPath := filepath.Join(ec.Dest, "checksums.txt")
	f, err := os.Create(manifestPath)
	if err != nil {
		return fmt.Errorf("create checksums.txt: %w", err)
	}
	defer f.Close()

	// Sort manifest by filename for consistent output
	sort.Slice(ec.Manifest, func(i, j int) bool {
		return ec.Manifest[i].FileName < ec.Manifest[j].FileName
	})

	for _, entry := range ec.Manifest {
		if _, err := fmt.Fprintf(f, "%s  %s\n", entry.Hash, entry.FileName); err != nil {
			return fmt.Errorf("write checksums.txt: %w", err)
		}
	}

	ec.app.Log().Info("Created checksums.txt", "path", manifestPath)
	return nil
}

func (ec *ExportCmd) handleGroup(ctx context.Context, group *assets.Group) error {
	for _, asset := range group.Assets {
		if err := ec.exportAsset(ctx, asset); err != nil {
			ec.app.Log().Error("Failed to export asset", "asset", asset.OriginalFileName, "err", err)
		}
	}
	return nil
}

func (ec *ExportCmd) exportAsset(ctx context.Context, asset *assets.Asset) error {

	if asset.Trashed {
		return nil // Skip trashed if they pass through (adapter might have filtered them already)
	}

	// Determine destination path
	captureDate := asset.CaptureDate
	if captureDate.IsZero() {
		captureDate = asset.FileDate
	}

	year := captureDate.Format("2006")
	month := captureDate.Format("01")

	destDir := filepath.Join(ec.Dest, year, month)
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Errorf("create dir: %w", err)
	}

	destPath := filepath.Join(destDir, asset.OriginalFileName)

	// Check idempotency
	if _, err := os.Stat(destPath); err == nil {
		ec.app.Log().Info("Skipping existing file", "path", destPath)
		return nil
	}

	// Copy content
	r, err := asset.File.Open()
	if err != nil {
		return fmt.Errorf("open source: %w", err)
	}
	defer r.Close()

	w, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("create dest: %w", err)
	}
	defer w.Close()

	var writers io.Writer = w
	var sha256Hash hash.Hash

	if ec.CreateChecksums {
		sha256Hash = sha256.New()
		writers = io.MultiWriter(w, sha256Hash)
	}

	copied, err := io.Copy(writers, r)
	if err != nil {
		return fmt.Errorf("copy content: %w", err)
	}

	if ec.CreateChecksums {
		relPath, err := filepath.Rel(ec.Dest, destPath)
		if err != nil {
			relPath = filepath.Base(destPath) // Fallback
		}
		ec.Manifest = append(ec.Manifest, ManifestEntry{
			Date:     captureDate,
			FileName: relPath,
			Hash:     hex.EncodeToString(sha256Hash.Sum(nil)),
			Size:     copied,
		})
	}

	// Restore mtime
	if !captureDate.IsZero() {
		if err := os.Chtimes(destPath, time.Now(), captureDate); err != nil {
			ec.app.Log().Warn("Failed to set file dates", "path", destPath, "err", err)
		}
	}

	ec.app.Log().Info("Exported", "path", destPath)
	return nil
}
