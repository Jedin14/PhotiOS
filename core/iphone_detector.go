//go:build !cli

package core

import (
	"log/slog"
	"runtime"
	"slices"
	"sync"
	"time"
)

// Phone kinds, used by the frontend for icons and connection hints.
const (
	PhoneKindIPhone  = "iphone"
	PhoneKindAndroid = "android"
	PhoneKindStorage = "storage" // a removable drive or card with a DCIM folder
)

// PhoneDevice is a connected phone, camera or card that photos can be read from.
type PhoneDevice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// PhoneState is everything the frontend needs to draw the connected devices.
type PhoneState struct {
	Devices []PhoneDevice `json:"devices"`
	// Problem explains why phones cannot be detected on this computer, if so.
	Problem string `json:"problem"`
}

// phoneLister asks the operating system for connected devices. It is created
// and used on a single OS thread, as Windows COM requires.
type phoneLister interface {
	list() ([]PhoneDevice, error)
	close()
}

const (
	detectInterval = 1200 * time.Millisecond
	// A phone briefly drops off USB while the user taps "Trust" or changes the
	// USB mode, so it has to be missing for this many checks before it is gone.
	missesBeforeGone = 3
)

// PhoneDetector watches for phones being plugged in and removed.
type PhoneDetector struct {
	mu        sync.Mutex
	state     PhoneState
	misses    map[string]int
	onChange  func(PhoneState)
	newLister func() (phoneLister, error)
	logger    *slog.Logger
	stopOnce  sync.Once
	startOnce sync.Once
	stopCh    chan struct{}
}

// NewPhoneDetector creates a detector that calls onChange whenever the set of
// connected devices changes.
func NewPhoneDetector(logger *slog.Logger, onChange func(PhoneState)) *PhoneDetector {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &PhoneDetector{
		state:     PhoneState{Devices: []PhoneDevice{}},
		misses:    make(map[string]int),
		onChange:  onChange,
		newLister: newPhoneLister,
		logger:    logger,
		stopCh:    make(chan struct{}),
	}
}

// Start begins watching. Calling it again has no effect.
func (d *PhoneDetector) Start() {
	d.startOnce.Do(func() { go d.loop() })
}

// Stop ends watching.
func (d *PhoneDetector) Stop() {
	d.stopOnce.Do(func() { close(d.stopCh) })
}

// State returns the devices connected right now.
func (d *PhoneDetector) State() PhoneState {
	d.mu.Lock()
	defer d.mu.Unlock()
	return PhoneState{Devices: slices.Clone(d.state.Devices), Problem: d.state.Problem}
}

// Device looks up a connected device by ID.
func (d *PhoneDetector) Device(id string) (PhoneDevice, bool) {
	for _, device := range d.State().Devices {
		if device.ID == id {
			return device, true
		}
	}
	return PhoneDevice{}, false
}

func (d *PhoneDetector) loop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	lister, err := d.newLister()
	if err != nil {
		d.logger.Error("phone detection unavailable", "error", err)
		d.update(nil, err.Error())
	}
	if lister == nil {
		return
	}
	defer lister.close()

	problem := ""
	if err != nil {
		problem = err.Error()
	}

	ticker := time.NewTicker(detectInterval)
	defer ticker.Stop()
	for {
		// A failed check says nothing about what is connected, so keep the
		// last known devices rather than making them flicker.
		if devices, listErr := lister.list(); listErr != nil {
			d.logger.Debug("phone check failed", "error", listErr)
		} else {
			d.update(devices, problem)
		}
		select {
		case <-d.stopCh:
			return
		case <-ticker.C:
		}
	}
}

// update merges a fresh device list into the state and reports any change.
func (d *PhoneDetector) update(found []PhoneDevice, problem string) {
	d.mu.Lock()
	next := make([]PhoneDevice, 0, len(found))
	for _, known := range d.state.Devices {
		if i := slices.IndexFunc(found, func(f PhoneDevice) bool { return f.ID == known.ID }); i >= 0 {
			delete(d.misses, known.ID)
			next = append(next, found[i])
			continue
		}
		d.misses[known.ID]++
		if d.misses[known.ID] < missesBeforeGone {
			next = append(next, known)
		} else {
			delete(d.misses, known.ID)
		}
	}
	for _, device := range found {
		if !slices.ContainsFunc(next, func(n PhoneDevice) bool { return n.ID == device.ID }) {
			next = append(next, device)
		}
	}
	changed := problem != d.state.Problem || !slices.Equal(next, d.state.Devices)
	d.state = PhoneState{Devices: next, Problem: problem}
	d.mu.Unlock()

	if changed && d.onChange != nil {
		d.onChange(d.State())
	}
}
