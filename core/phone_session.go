//go:build !cli

package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// errPhoneLocked means the phone is connected but is not sharing its storage:
// it is locked, not trusted yet, or (on Android) in "charging only" mode.
var errPhoneLocked = errors.New("phone storage is not available")

// phoneFile is one photo or video as listed by the device.
type phoneFile struct {
	id       string // device-specific handle used to read the file
	dir      string // slash-separated folder on the device
	name     string
	size     int64
	modified time.Time // zero when the device does not say
}

// phoneSession reads one device. All calls come from a single OS thread.
type phoneSession interface {
	// list finds every supported photo and video, reporting the running count.
	list(ctx context.Context, found func(count int)) ([]phoneFile, error)
	// localPath returns the file's path when it can be read in place, or "" if
	// it has to be copied from the device with fetch.
	localPath(file phoneFile) string
	fetch(ctx context.Context, file phoneFile, w io.Writer) error
	close()
}

// folderSession reads a mounted drive or card. Files are used in place.
type folderSession struct {
	root string // the DCIM folder
}

func (s folderSession) list(ctx context.Context, found func(count int)) ([]phoneFile, error) {
	if _, err := os.Stat(s.root); err != nil {
		return nil, errPhoneLocked
	}
	var files []phoneFile
	err := filepath.WalkDir(s.root, func(path string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return nil // unreadable entry: keep going with the rest
		}
		if entry.IsDir() {
			if path != s.root && strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".") || !isSupportedByGooglePhotos(path) {
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		files = append(files, phoneFile{
			id:       path,
			dir:      filepath.ToSlash(filepath.Dir(path)),
			name:     entry.Name(),
			size:     info.Size(),
			modified: info.ModTime(),
		})
		if found != nil {
			found(len(files))
		}
		return nil
	})
	return files, err
}

func (s folderSession) localPath(file phoneFile) string { return file.id }

func (s folderSession) fetch(_ context.Context, _ phoneFile, _ io.Writer) error {
	return errors.New("files on a drive are read in place")
}

func (s folderSession) close() {}

// openPhone opens a device found by the detector.
func openPhone(device PhoneDevice) (phoneSession, error) {
	if device.Kind == PhoneKindStorage {
		return folderSession{root: device.ID}, nil
	}
	return openPortableDevice(device)
}

// localWriteError marks a failure to save a copy on this computer, such as a
// full disk, as opposed to a problem with the phone.
type localWriteError struct{ err error }

func (e *localWriteError) Error() string { return "save copy: " + e.err.Error() }
func (e *localWriteError) Unwrap() error { return e.err }

// unreadableFoldersError comes with a usable but incomplete list of files.
type unreadableFoldersError struct{ count int }

func (e *unreadableFoldersError) Error() string {
	return fmt.Sprintf("%d folder(s) on the phone could not be read", e.count)
}
