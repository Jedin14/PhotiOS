package core

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
)

// IsValidMediaFile checks whether a file on disk exists, is non-empty (>1024 bytes),
// and begins with recognized image/video container/codec magic bytes.
// This filters out 0-byte ghost copies and Apple iCloud/AAE metadata plists/stubs.
func IsValidMediaFile(filePath string) bool {
	info, err := os.Stat(filePath)
	if err != nil || info.Size() < 1024 {
		return false
	}

	f, err := os.Open(filePath)
	if err != nil {
		return false
	}
	defer f.Close()

	header := make([]byte, 16)
	n, err := f.Read(header)
	if err != nil {
		return false
	}
	return hasMediaSignature(header[:n], filePath)
}

// isValidMedia is IsValidMediaFile for a file that is still in memory.
func isValidMedia(data []byte, fileName string) bool {
	return len(data) >= 1024 && hasMediaSignature(data[:16], fileName)
}

func hasMediaSignature(header []byte, filePath string) bool {
	n := len(header)
	if n < 8 {
		return false
	}

	// 1. JPEG: 0xFF, 0xD8, 0xFF
	if header[0] == 0xFF && header[1] == 0xD8 && header[2] == 0xFF {
		return true
	}

	// 2. PNG: 0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'
	if bytes.HasPrefix(header, []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
		return true
	}

	// 3. GIF: 'GIF87a' or 'GIF89a'
	if bytes.HasPrefix(header, []byte("GIF8")) {
		return true
	}

	// 4. WebP: 'RIFF....WEBP'
	if bytes.HasPrefix(header, []byte("RIFF")) && n >= 12 && string(header[8:12]) == "WEBP" {
		return true
	}

	// 5. TIFF / DNG: 'II*\x00' or 'MM\x00*'
	if bytes.HasPrefix(header, []byte{0x49, 0x49, 0x2A, 0x00}) || bytes.HasPrefix(header, []byte{0x4D, 0x4D, 0x00, 0x2A}) {
		return true
	}

	// 6. ISO Base Media File Format (HEIC, HEIF, AVIF, MOV, MP4):
	// Box format: 4-byte box length + 4-byte box type
	boxType := string(header[4:8])
	switch boxType {
	case "ftyp", "moov", "wide", "mdat", "free", "skip":
		return true
	}

	return hasOtherMediaSignature(header[:n], strings.ToLower(filepath.Ext(filePath)))
}

// hasOtherMediaSignature recognizes the less common formats Google Photos takes.
func hasOtherMediaSignature(header []byte, ext string) bool {
	for _, signature := range [][]byte{
		{0x1A, 0x45, 0xDF, 0xA3},       // MKV, WebM
		{0x30, 0x26, 0xB2, 0x75},       // WMV, ASF
		{0x00, 0x00, 0x01, 0xBA},       // MPEG program stream
		{0x00, 0x00, 0x01, 0xB3},       // MPEG video
		{0x00, 0x00, 0x01, 0x00},       // ICO
		{'I', 'I', 'R', 'O'},           // ORF
		{'I', 'I', 'R', 'S'},           // ORF
		{'I', 'I', 'U', 0x00},          // RW2
		{'F', 'U', 'J', 'I', 'F', 'I'}, // RAF
	} {
		if bytes.HasPrefix(header, signature) {
			return true
		}
	}
	if bytes.HasPrefix(header, []byte("RIFF")) && len(header) >= 12 && string(header[8:11]) == "AVI" {
		return true
	}
	// These signatures are too short to trust without a matching extension.
	switch ext {
	case ".bmp":
		return bytes.HasPrefix(header, []byte("BM"))
	case ".ts", ".m2t", ".m2ts", ".mts", ".tod", ".mod":
		return header[0] == 0x47 || header[4] == 0x47
	}
	return false
}
