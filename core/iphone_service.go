//go:build !cli

package core

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

// IPhoneService is a Wails-bound service that exposes connected phones, both
// iPhone and Android, to the frontend: detection, scanning and thumbnails.
type IPhoneService struct {
	detector      *PhoneDetector
	configManager *ConfigManager
	logger        *slog.Logger
	emitEvent     func(name string, data any)

	mu         sync.Mutex
	cancelScan context.CancelCauseFunc
	scanDevice string
	// photos holds the current scan's findings by path. Only these files may be
	// uploaded or shown through this service.
	photos map[string]PhonePhoto
}

// NewIPhoneService creates a phone service that uses the given event emitter.
func NewIPhoneService(configManager *ConfigManager, emitEvent func(name string, data any)) *IPhoneService {
	logger := slog.New(slog.DiscardHandler)
	s := &IPhoneService{
		configManager: configManager,
		logger:        logger,
		emitEvent:     emitEvent,
		photos:        make(map[string]PhonePhoto),
	}
	s.detector = NewPhoneDetector(logger, s.devicesChanged)
	return s
}

func (s *IPhoneService) devicesChanged(state PhoneState) {
	s.mu.Lock()
	cancel := s.cancelScan
	device := s.scanDevice
	s.mu.Unlock()
	if cancel != nil {
		connected := false
		for _, d := range state.Devices {
			connected = connected || d.ID == device
		}
		if !connected {
			cancel(errPhoneDisconnected)
		}
	}
	s.emitEvent("phones-changed", state)
}

// StartDetection begins watching for phones, reporting to logger. Called once
// at app startup, before anything else is running.
//
//wails:ignore
func (s *IPhoneService) StartDetection(logger *slog.Logger) {
	if logger != nil {
		s.logger = logger
		s.detector.logger = logger
	}
	s.detector.Start()
	go pruneThumbnails(30 * 24 * time.Hour)
}

// StopDetection ends detection and any running scan.
//
//wails:ignore
func (s *IPhoneService) StopDetection() {
	s.CancelScan()
	s.detector.Stop()
}

// GetPhones returns the devices connected right now. The frontend calls this
// when it loads, to pick up phones that were plugged in before the app started.
func (s *IPhoneService) GetPhones() PhoneState { return s.detector.State() }

// ScanPhone starts looking for photos on a device that are not in Google Photos
// yet, replacing any scan in progress. Every event about this scan carries scanID.
func (s *IPhoneService) ScanPhone(deviceID string, scanID int64) error {
	device, ok := s.detector.Device(deviceID)
	if !ok {
		return errors.New("that phone is no longer connected")
	}
	options := s.configManager.SessionUploadOptions()
	api, err := NewApi(options.Api)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancelCause(context.Background())
	s.mu.Lock()
	if s.cancelScan != nil {
		s.cancelScan(errScanCancelled)
	}
	s.cancelScan = cancel
	s.scanDevice = deviceID
	photos := make(map[string]PhonePhoto)
	s.photos = photos
	s.mu.Unlock()

	scan := &phoneScan{
		id:     scanID,
		device: device,
		logger: s.logger,
		open:   openPhone,
		connected: func() bool {
			_, ok := s.detector.Device(deviceID)
			return ok
		},
		isRemote: func(ctx context.Context, hash []byte) (bool, error) {
			key, err := api.findRemoteMediaByHash(ctx, hash)
			return key != "", err
		},
		account:     api.account,
		pairLive:    options.PairLivePhotos,
		upgradeLive: options.UpdateExistingPhotosToLive,
		onProgress: func(progress PhoneScanProgress) {
			s.mu.Lock()
			for _, photo := range progress.Photos {
				photos[photo.Path] = photo
			}
			s.mu.Unlock()
			s.emitEvent("phone-scan-progress", progress)
		},
		unlockRetry:    unlockRetry,
		unlockPatience: unlockPatience,
	}
	go func() {
		result := scan.run(ctx)
		cancel(nil)
		s.logger.Info("phone scan finished", "device", device.Name, "total", result.Total,
			"synced", result.Synced, "unsynced", result.Unsynced, "problem", result.Problem)
		s.emitEvent("phone-scan-complete", result)
	}()
	return nil
}

// CancelScan stops a scan in progress. Photos found so far stay available.
func (s *IPhoneService) CancelScan() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancelScan != nil {
		s.cancelScan(errScanCancelled)
	}
}

// PhoneUploadProblem tells the frontend that an upload from the grid did not
// start, or started without some of the photos.
type PhoneUploadProblem struct {
	Started bool `json:"started"`
	// Missing counts photos whose file is gone, such as after removing a card.
	Missing int `json:"missing"`
}

// UploadPaths turns photos picked in the grid into files to upload, adding the
// videos of Live Photos. Anything that did not come from the scan is dropped.
// Files that no longer exist are counted instead, because a single missing file
// would otherwise stop the whole upload.
//
//wails:ignore
func (s *IPhoneService) UploadPaths(selected []string) (paths []string, missing int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	paths = make([]string, 0, len(selected))
	for _, path := range selected {
		photo, ok := s.photos[path]
		if !ok {
			continue
		}
		if _, err := os.Stat(path); err != nil {
			missing++
			continue
		}
		paths = append(paths, path)
		if photo.liveVideoPath == "" {
			continue
		}
		if _, err := os.Stat(photo.liveVideoPath); err == nil {
			paths = append(paths, photo.liveVideoPath)
		}
	}
	return paths, missing
}

// PhoneMediaPath is where the frontend loads thumbnails and previews from.
const PhoneMediaPath = "/phone-media"

// MediaMiddleware serves thumbnails as ordinary images. Compared with passing
// them through events, the browser can load just what is on screen, cache it
// and decode it in the background.
//
//wails:ignore
func (s *IPhoneService) MediaMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != PhoneMediaPath {
			next.ServeHTTP(w, r)
			return
		}
		query := r.URL.Query()
		path := query.Get("path")
		s.mu.Lock()
		_, known := s.photos[path]
		s.mu.Unlock()
		if !known {
			http.NotFound(w, r)
			return
		}
		size, _ := strconv.Atoi(query.Get("size"))
		data, err := GenerateThumbnail(r.Context(), path, min(max(size, 64), 1080))
		if err != nil {
			s.logger.Debug("thumbnail failed", "path", path, "error", err)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, max-age=86400")
		_, _ = w.Write(data)
	})
}
