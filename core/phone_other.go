//go:build !windows && !cli

package core

import (
	"errors"
	"path/filepath"
	"runtime"
)

// mountLister finds mounted cards and cameras. Phones speak MTP/PTP, which only
// the Windows build supports.
type mountLister struct{}

func newPhoneLister() (phoneLister, error) { return mountLister{}, nil }

func (mountLister) list() ([]PhoneDevice, error) {
	patterns := []string{"/media/*/*/DCIM", "/run/media/*/*/DCIM"}
	if runtime.GOOS == "darwin" {
		patterns = []string{"/Volumes/*/DCIM"}
	}
	var devices []PhoneDevice
	for _, pattern := range patterns {
		matches, _ := filepath.Glob(pattern)
		for _, match := range matches {
			devices = append(devices, PhoneDevice{
				ID:   match,
				Name: filepath.Base(filepath.Dir(match)),
				Kind: PhoneKindStorage,
			})
		}
	}
	return devices, nil
}

func (mountLister) close() {}

func openPortableDevice(PhoneDevice) (phoneSession, error) {
	return nil, errors.New("reading phones over USB is only supported on Windows")
}
