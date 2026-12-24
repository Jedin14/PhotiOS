//go:build !cli

package core

import (
	"bytes"
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"time"

	// Register decoders for thumbnail generation
	_ "image/gif"
	_ "image/png"
)

// thumbnailSlots limits how many thumbnails are made at once, so that opening a
// large grid does not use up the whole CPU.
var thumbnailSlots = make(chan struct{}, 4)

// scaleImage resamples an image to target dimensions using pure Go.
func scaleImage(src image.Image, targetWidth, targetHeight int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, targetWidth, targetHeight))
	bounds := src.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW == 0 || srcH == 0 {
		return dst
	}

	for y := 0; y < targetHeight; y++ {
		sy := bounds.Min.Y + (y*srcH)/targetHeight
		for x := 0; x < targetWidth; x++ {
			sx := bounds.Min.X + (x*srcW)/targetWidth
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}

// GenerateThumbnail creates a small JPEG thumbnail from a photo file.
// It checks for a cached copy on disk, tries OS platform extraction
// (supporting HEIC, MOV, MP4, etc.), and falls back to Go standard image decoders.
func GenerateThumbnail(ctx context.Context, filePath string, maxSize int) ([]byte, error) {
	if maxSize <= 0 {
		maxSize = 160
	}

	info, err := os.Stat(filePath)
	if err != nil {
		return nil, fmt.Errorf("stat: %w", err)
	}

	// 1. Check disk cache if available
	thumbDir := thumbnailDir()
	_ = os.MkdirAll(thumbDir, 0o755)
	hash := sha1.Sum(fmt.Appendf(nil, "%s_%d_%d_%d", filePath, info.Size(), info.ModTime().Unix(), maxSize))
	cacheFile := filepath.Join(thumbDir, fmt.Sprintf("%x.jpg", hash))

	if data, err := os.ReadFile(cacheFile); err == nil && len(data) > 0 {
		return data, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	select {
	case thumbnailSlots <- struct{}{}:
	case <-ctx.Done(): // scrolled past before its turn came
		return nil, ctx.Err()
	}
	defer func() { <-thumbnailSlots }()

	// 2. Try platform-native extractor (Windows Shell IShellItemImageFactory for HEIC/MOV/etc)
	if thumb, err := getPlatformThumbnail(filePath, maxSize); err == nil && len(thumb) > 0 {
		_ = os.WriteFile(cacheFile, thumb, 0o644)
		return thumb, nil
	}

	// 3. Fallback to standard Go image decoders
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("open: %w", err)
	}
	defer func() { _ = f.Close() }()

	src, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}

	bounds := src.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, errors.New("invalid dimensions")
	}

	var newWidth, newHeight int
	if width > height {
		newWidth = maxSize
		newHeight = int(float64(height) * float64(maxSize) / float64(width))
	} else {
		newHeight = maxSize
		newWidth = int(float64(width) * float64(maxSize) / float64(height))
	}

	if newWidth < 1 {
		newWidth = 1
	}
	if newHeight < 1 {
		newHeight = 1
	}

	dst := scaleImage(src, newWidth, newHeight)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 70}); err != nil {
		return nil, fmt.Errorf("encode: %w", err)
	}

	data := buf.Bytes()
	_ = os.WriteFile(cacheFile, data, 0o644)
	return data, nil
}

func thumbnailDir() string { return filepath.Join(appDataDir(), "phone_thumbs") }

// pruneThumbnails removes thumbnails that were made long ago, so that the cache
// does not grow forever. They are made again if needed.
func pruneThumbnails(maxAge time.Duration) {
	entries, err := os.ReadDir(thumbnailDir())
	if err != nil {
		return
	}
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && !entry.IsDir() && time.Since(info.ModTime()) > maxAge {
			_ = os.Remove(filepath.Join(thumbnailDir(), entry.Name()))
		}
	}
}
