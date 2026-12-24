//go:build !cli

package core

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// PhonePhoto is a photo or video on the phone that is not in Google Photos yet.
type PhonePhoto struct {
	Path      string `json:"path"`
	FileName  string `json:"fileName"`
	Size      int64  `json:"size"`
	Extension string `json:"extension"`
	// Modified is in Unix milliseconds, or 0 when the phone does not say.
	Modified int64 `json:"modified"`
	// IsLive marks a Live Photo whose video is uploaded along with it.
	IsLive bool `json:"isLive"`

	liveVideoPath string
}

// PhoneScanProgress is sent a few times a second while a scan runs. Photos
// holds only what was found since the previous update.
type PhoneScanProgress struct {
	ScanID   int64  `json:"scanId"`
	DeviceID string `json:"deviceId"`
	// Phase is "waiting" (phone locked), "listing" or "checking".
	Phase    string       `json:"phase"`
	Total    int          `json:"total"`
	Scanned  int          `json:"scanned"`
	Unsynced int          `json:"unsynced"`
	Synced   int          `json:"synced"`
	Photos   []PhonePhoto `json:"photos"`

	// Bytes count only what has to be read from the phone in this scan.
	BytesTotal     int64 `json:"bytesTotal"`
	BytesDone      int64 `json:"bytesDone"`
	BytesPerSecond int64 `json:"bytesPerSecond"`
	// CheckedTo is the date, in Unix milliseconds, down to which every photo has
	// been read, or 0 when that is not known.
	CheckedTo int64 `json:"checkedTo"`
	// LargeLeft counts the large videos still to go once all photos are done.
	LargeLeft int `json:"largeLeft"`
	// Converting is set when the phone seems to convert photos as it sends them.
	Converting bool `json:"converting"`
}

// Reasons a scan ended early, for PhoneScanResult.Problem.
const (
	scanProblemLocked       = "locked"
	scanProblemDisconnected = "disconnected"
	scanProblemCancelled    = "cancelled"
	scanProblemSave         = "save-failed"
	scanProblemOther        = "failed"
)

// PhoneScanResult summarizes a finished scan.
type PhoneScanResult struct {
	ScanID   int64  `json:"scanId"`
	DeviceID string `json:"deviceId"`
	Total    int    `json:"total"`
	Unsynced int    `json:"unsynced"`
	Synced   int    `json:"synced"`
	// Unreadable counts files and folders the phone refused to hand over.
	Unreadable int `json:"unreadable"`
	// Unchecked counts photos listed as new because Google could not be asked.
	Unchecked int `json:"unchecked"`
	// Problem is empty when the whole phone was scanned.
	Problem string `json:"problem"`
	Detail  string `json:"detail"`
}

var (
	errScanCancelled     = errors.New("scan cancelled")
	errPhoneDisconnected = errors.New("phone disconnected")
)

const (
	checkWorkers     = 16
	checkTimeout     = 30 * time.Second
	progressInterval = 120 * time.Millisecond
	unlockRetry      = 1500 * time.Millisecond
	unlockPatience   = 2 * time.Minute
	// After this many failed reads in a row, make sure the phone is still there.
	failuresBeforeCheck = 4
	// iPhones refuse photos that are only in iCloud, sometimes many together,
	// but at this point something else is wrong.
	maxFailuresInARow = 100
)

const (
	// Files up to this size are held in memory until it is known whether they
	// need uploading, so photos that are backed up never touch the disk.
	maxMemoryFile = 32 << 20
	// memoryBudget limits all files held at once.
	memoryBudget = 256 << 20
)

// phoneScan is one run over one device.
//
// USB is by far the slowest part and handles one transfer at a time, so a single
// reader does nothing but read: newest photos first, then large videos. A pool
// of workers hashes what was read, asks Google Photos about it, and saves the
// files that need uploading.
type phoneScan struct {
	id     int64
	device PhoneDevice
	logger *slog.Logger

	open      func(PhoneDevice) (phoneSession, error)
	connected func() bool
	// isRemote reports whether the account already has a file with this hash.
	isRemote func(ctx context.Context, hash []byte) (bool, error)
	account  string
	// pairLive keeps Live Photo videos together with their photos.
	pairLive bool
	// upgradeLive also offers photos whose video is missing from the library.
	upgradeLive bool

	onProgress func(PhoneScanProgress)

	unlockRetry    time.Duration
	unlockPatience time.Duration

	memory *byteBudget
	stop   context.CancelCauseFunc // ends the scan early, for instance when the disk is full

	mu       sync.Mutex
	progress PhoneScanProgress
	result   PhoneScanResult
	timing   scanTiming
	fileDone int64 // bytes read so far of the file in progress
	fileSize int64
	speed    speedMeter
}

// scanItem is one entry in the photo grid: a file and, for a Live Photo, its video.
type scanItem struct {
	file  phoneFile
	video *phoneFile
}

// scannedFile is a file whose content is known.
type scannedFile struct {
	source phoneFile
	path   string
	hash   []byte
	copied bool // path is a temporary copy made by the app
	// data holds the content while it is only in memory. It is then not hashed
	// or saved yet.
	data []byte
	held int64 // bytes taken from the memory budget
}

type scanJob struct {
	photo PhonePhoto
	still scannedFile
	video *scannedFile
}

func (s *phoneScan) run(ctx context.Context) PhoneScanResult {
	s.progress = PhoneScanProgress{ScanID: s.id, DeviceID: s.device.ID, Phase: "listing"}
	s.result = PhoneScanResult{ScanID: s.id, DeviceID: s.device.ID}

	s.memory = newByteBudget(memoryBudget)
	work, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	s.stop = stop

	started := time.Now()
	stopTicker := s.startProgressTicker()
	err := s.scan(work)
	stopTicker()
	s.timing.total = time.Since(started)

	// A worker that could not go on is the reason, whatever the reader saw.
	var saveErr *localWriteError
	if cause := context.Cause(work); ctx.Err() == nil && errors.As(cause, &saveErr) {
		err = cause
	}
	s.result.Problem, s.result.Detail = scanProblem(ctx, err)
	s.writeReport()
	return s.result
}

func scanProblem(ctx context.Context, err error) (problem, detail string) {
	var saveErr *localWriteError
	switch {
	case ctx.Err() != nil && errors.Is(context.Cause(ctx), errPhoneDisconnected), errors.Is(err, errPhoneDisconnected):
		return scanProblemDisconnected, ""
	case ctx.Err() != nil:
		return scanProblemCancelled, ""
	case err == nil:
		return "", ""
	case errors.Is(err, errPhoneLocked):
		return scanProblemLocked, ""
	case errors.As(err, &saveErr):
		return scanProblemSave, saveErr.err.Error()
	default:
		return scanProblemOther, err.Error()
	}
}

func (s *phoneScan) scan(ctx context.Context) error {
	session, files, err := s.listWhenUnlocked(ctx)
	if err != nil {
		return err
	}
	defer session.close()
	defer func(start time.Time) { s.timing.reading = time.Since(start) }(time.Now())

	items := groupPhoneFiles(files, s.device.Kind, s.pairLive)
	s.mu.Lock()
	s.result.Total = len(items)
	s.progress.Phase = "checking"
	s.progress.Total = len(items)
	s.progress.Converting = s.device.Kind == PhoneKindIPhone && looksConverted(files)
	s.mu.Unlock()

	items = s.skipKnown(ctx, items)
	photos, large := splitLarge(items)

	jobs := make(chan scanJob, 4*checkWorkers)
	var workers sync.WaitGroup
	for range checkWorkers {
		workers.Go(func() {
			for job := range jobs {
				held := job.still.held
				if job.video != nil {
					held += job.video.held
				}
				s.check(ctx, job)
				s.memory.release(held)
			}
		})
	}
	if err = s.read(ctx, session, photos, jobs); err == nil {
		s.mu.Lock()
		s.progress.CheckedTo = 0
		s.progress.LargeLeft = len(large)
		s.mu.Unlock()
		err = s.read(ctx, session, large, jobs)
	}
	close(jobs)
	workers.Wait()
	return err
}

// skipKnown removes everything already known to be in Google Photos, without
// touching the phone, and adds up what is left to read.
func (s *phoneScan) skipKnown(ctx context.Context, items []scanItem) []scanItem {
	unknown := items[:0:0]
	var bytes int64
	for _, item := range items {
		if ctx.Err() != nil {
			break
		}
		if s.knownSynced(item.file) && (item.video == nil || !s.upgradeLive || s.knownSynced(*item.video)) {
			s.count(func() { s.result.Synced++ })
			continue
		}
		unknown = append(unknown, item)
		bytes += item.size()
	}
	s.mu.Lock()
	s.progress.BytesTotal = bytes
	s.mu.Unlock()
	return unknown
}

func (item scanItem) size() int64 {
	size := item.file.size
	if item.video != nil {
		size += item.video.size
	}
	return size
}

// splitLarge puts big files, in practice longer videos, last. A few of them can
// take longer than thousands of photos.
func splitLarge(items []scanItem) (photos, large []scanItem) {
	for _, item := range items {
		if item.file.size > maxMemoryFile {
			large = append(large, item)
		} else {
			photos = append(photos, item)
		}
	}
	return photos, large
}

// looksConverted guesses whether an iPhone is set to convert photos to JPEG
// while sending them, which is slow and loses quality. An iPhone that keeps its
// originals nearly always has some HEIC files.
func looksConverted(files []phoneFile) bool {
	jpegs := 0
	for _, file := range files {
		switch strings.ToLower(filepath.Ext(file.name)) {
		case ".heic", ".heif":
			return false
		case ".jpg", ".jpeg":
			jpegs++
		}
	}
	return jpegs >= 20
}

// listWhenUnlocked lists the phone, waiting for the user to unlock it if needed.
func (s *phoneScan) listWhenUnlocked(ctx context.Context) (phoneSession, []phoneFile, error) {
	deadline := time.Now().Add(s.unlockPatience)
	for {
		session, err := s.open(s.device)
		if err == nil {
			var files []phoneFile
			started := time.Now()
			files, err = session.list(ctx, func(count int) {
				s.mu.Lock()
				s.progress.Phase = "listing"
				s.progress.Total = count
				s.mu.Unlock()
			})
			var partial *unreadableFoldersError
			if errors.As(err, &partial) {
				s.logger.Warn("phone list incomplete", "error", err)
				s.result.Unreadable += partial.count
				err = nil
			}
			if err == nil {
				s.timing.listing = time.Since(started)
				s.timing.files = len(files)
				return session, files, nil
			}
			session.close()
		}
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		if !errors.Is(err, errPhoneLocked) || time.Now().After(deadline) {
			return nil, nil, err
		}
		s.mu.Lock()
		s.progress.Phase = "waiting"
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-time.After(s.unlockRetry):
		}
	}
}

// groupPhoneFiles turns a raw file list into grid entries, newest first.
//
// iPhones can list one shot as both HEIC and JPG; only the original HEIC is
// kept. There, a MOV beside a still of the same name is that Live Photo's video
// and never appears on its own. Files in different folders are always distinct,
// even when their names match.
func groupPhoneFiles(files []phoneFile, kind string, pairLive bool) []scanItem {
	// Android does not take Live Photos, and on a card a matching name may be a
	// coincidence, so there a MOV is only absorbed when it will be uploaded too.
	absorbVideos := kind == PhoneKindIPhone || kind == PhoneKindStorage && pairLive

	type shot struct {
		still, video int // indexes into files, or -1
	}
	isStill := func(ext string) bool { return ext == ".heic" || ext == ".heif" || ext == ".jpg" || ext == ".jpeg" }

	shots := make(map[string]*shot)
	skip := make([]bool, len(files))
	for i, file := range files {
		ext := strings.ToLower(filepath.Ext(file.name))
		if !isStill(ext) && (ext != ".mov" || !absorbVideos) {
			continue
		}
		key := strings.ToLower(file.dir + "/" + strings.TrimSuffix(file.name, filepath.Ext(file.name)))
		group := shots[key]
		if group == nil {
			group = &shot{still: -1, video: -1}
			shots[key] = group
		}
		switch {
		case ext == ".mov":
			group.video = i
		case group.still < 0:
			group.still = i
		case strings.HasPrefix(ext, ".hei"):
			skip[group.still] = true
			group.still = i
		default:
			skip[i] = true
		}
	}

	videos := make(map[int]*phoneFile)
	for _, group := range shots {
		if group.still >= 0 && group.video >= 0 {
			skip[group.video] = true
			if pairLive {
				videos[group.still] = &files[group.video]
			}
		}
	}

	items := make([]scanItem, 0, len(files))
	for i, file := range files {
		if !skip[i] {
			items = append(items, scanItem{file: file, video: videos[i]})
		}
	}
	slices.SortStableFunc(items, func(a, b scanItem) int {
		if c := b.file.modified.Compare(a.file.modified); c != 0 {
			return c
		}
		return cmp.Compare(b.file.name, a.file.name)
	})
	return items
}

// read works through the phone one file at a time and hands each on for checking.
func (s *phoneScan) read(ctx context.Context, session phoneSession, items []scanItem, jobs chan<- scanJob) error {
	failures := 0
	for _, item := range items {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		s.beginFile(item.size())
		job, err := s.load(ctx, session, item)
		s.endFile(item)
		if err != nil {
			var saveErr *localWriteError
			if ctx.Err() != nil || errors.As(err, &saveErr) {
				return err
			}
			s.logger.Warn("could not read file from phone", "file", item.file.name, "error", err)
			s.count(func() { s.result.Unreadable++ })
			// Damaged files fail for good reason; only device errors add up.
			if errors.Is(err, errNotMedia) {
				failures = 0
				continue
			}
			failures++
			if failures >= failuresBeforeCheck && !s.connected() {
				return errPhoneDisconnected
			}
			if failures >= maxFailuresInARow {
				return fmt.Errorf("the phone stopped answering: %w", err)
			}
			continue
		}
		failures = 0
		select {
		case jobs <- *job:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

var errNotMedia = errors.New("not a photo or video")

// load reads an entry from the phone.
func (s *phoneScan) load(ctx context.Context, session phoneSession, item scanItem) (*scanJob, error) {
	still, err := s.content(ctx, session, item.file)
	if err != nil {
		return nil, err
	}
	photo := PhonePhoto{
		Path:      still.path,
		FileName:  item.file.name,
		Size:      item.file.size,
		Extension: strings.ToLower(filepath.Ext(item.file.name)),
	}
	if !item.file.modified.IsZero() {
		photo.Modified = item.file.modified.UnixMilli()
	}
	job := &scanJob{photo: photo, still: *still}
	if item.video != nil {
		video, err := s.content(ctx, session, *item.video)
		var saveErr *localWriteError
		switch {
		case err == nil:
			job.video = video
			job.photo.IsLive = true
			job.photo.Size += item.video.size
			job.photo.liveVideoPath = video.path
		case ctx.Err() != nil || errors.As(err, &saveErr):
			s.memory.release(still.held)
			return nil, err
		default:
			// The photo itself is fine, so offer it without its motion.
			s.logger.Warn("could not read Live Photo video", "file", item.video.name, "error", err)
		}
	}
	return job, nil
}

// contentKey identifies a file's content without reading it. Files without a
// size or date are not identifiable and are always read.
func (s *phoneScan) contentKey(file phoneFile) string {
	if file.size <= 0 || file.modified.IsZero() {
		return ""
	}
	return fmt.Sprintf("%s\t%s/%s\t%d\t%d", shortHash(s.device.ID), file.dir, file.name, file.size, file.modified.Unix())
}

func (s *phoneScan) knownHash(file phoneFile) []byte {
	key := s.contentKey(file)
	if key == "" {
		return nil
	}
	value, _ := contentLog.get(key)
	hash, err := hex.DecodeString(value)
	if err != nil || len(hash) != sha1.Size {
		return nil
	}
	return hash
}

func (s *phoneScan) knownSynced(file phoneFile) bool {
	hash := s.knownHash(file)
	if hash == nil || !isHashSynced(s.account, hash) {
		return false
	}
	// The copy was only needed for uploading.
	removeCopy(s.copyPath(file))
	return true
}

// content returns a file's path and hash, copying it from the phone if needed.
func (s *phoneScan) content(ctx context.Context, session phoneSession, file phoneFile) (*scannedFile, error) {
	path := session.localPath(file)
	copied := path == ""
	if copied {
		path = s.copyPath(file)
		if !s.haveCopy(path, file) {
			if file.size > 0 && file.size <= maxMemoryFile {
				loaded, err := s.readToMemory(ctx, session, file, path)
				if !errors.Is(err, errLargerThanListed) {
					return loaded, err
				}
			}
			return s.copyFromPhone(ctx, session, file, path)
		}
	}
	hash := s.knownHash(file)
	if !IsValidMediaFile(path) {
		return nil, fmt.Errorf("%s: %w", file.name, errNotMedia)
	}
	if hash == nil {
		var err error
		if hash, err = CalculateSHA1(ctx, path); err != nil {
			return nil, err
		}
		s.rememberContent(file, hash)
	}
	return &scannedFile{source: file, path: path, hash: hash, copied: copied}, nil
}

var errLargerThanListed = errors.New("file is larger than the phone said")

// readToMemory reads a file without hashing or saving it.
func (s *phoneScan) readToMemory(ctx context.Context, session phoneSession, file phoneFile, path string) (*scannedFile, error) {
	if err := s.memory.acquire(ctx, file.size); err != nil {
		return nil, err
	}
	data, err := s.readComplete(ctx, session, file)
	if err != nil {
		s.memory.release(file.size)
		return nil, err
	}
	return &scannedFile{source: file, path: path, copied: true, data: data, held: file.size}, nil
}

// readComplete reads a file into memory, with the same care for reads that end
// early as fetchComplete.
func (s *phoneScan) readComplete(ctx context.Context, session phoneSession, file phoneFile) ([]byte, error) {
	var previous []byte
	for {
		buffer := &memoryFile{data: make([]byte, 0, file.size), limit: maxMemoryFile}
		if err := session.fetch(ctx, file, io.MultiWriter(buffer, s.meter())); err != nil {
			if buffer.full {
				return nil, errLargerThanListed
			}
			return nil, err
		}
		if int64(len(buffer.data)) >= file.size || (previous != nil && bytes.Equal(buffer.data, previous)) {
			return buffer.data, nil
		}
		if previous != nil {
			return nil, fmt.Errorf("%s: got %d of %d bytes", file.name, len(buffer.data), file.size)
		}
		previous = buffer.data
	}
}

// memoryFile collects a file in memory, up to a limit.
type memoryFile struct {
	data  []byte
	limit int
	full  bool
}

func (m *memoryFile) Write(p []byte) (int, error) {
	if len(m.data)+len(p) > m.limit {
		m.full = true
		return 0, errLargerThanListed
	}
	m.data = append(m.data, p...)
	return len(p), nil
}

// prepare hashes a file that is in memory.
func (s *phoneScan) prepare(file *scannedFile) error {
	if file == nil || file.data == nil {
		return nil
	}
	if !isValidMedia(file.data, file.path) {
		return fmt.Errorf("%s: %w", file.source.name, errNotMedia)
	}
	hash := sha1.Sum(file.data)
	file.hash = hash[:]
	s.rememberContent(file.source, file.hash)
	return nil
}

// save writes a file that is in memory to its place on disk, for uploading.
func (s *phoneScan) save(file *scannedFile) error {
	if file == nil || file.data == nil {
		return nil
	}
	err := os.MkdirAll(filepath.Dir(file.path), 0o755)
	if err == nil {
		err = os.WriteFile(file.path+".part", file.data, 0o644)
	}
	if err == nil {
		err = finishCopy(file.path, file.source)
	}
	if err != nil {
		_ = os.Remove(file.path + ".part")
		return &localWriteError{err}
	}
	return nil
}

// finishCopy moves a complete copy into place. Uploads take their date from the
// file, so it keeps the one from the phone.
func finishCopy(path string, file phoneFile) error {
	partial := path + ".part"
	if !file.modified.IsZero() {
		_ = os.Chtimes(partial, file.modified, file.modified)
	}
	_ = os.Remove(path)
	return os.Rename(partial, path)
}

func (s *phoneScan) rememberContent(file phoneFile, hash []byte) {
	if key := s.contentKey(file); key != "" {
		contentLog.put(key, hex.EncodeToString(hash))
	}
}

func (s *phoneScan) haveCopy(path string, file phoneFile) bool {
	info, err := os.Stat(path)
	// The date is set last, so it also proves that the copy was completed.
	return err == nil && file.size > 0 && info.Size() == file.size &&
		!file.modified.IsZero() && info.ModTime().Unix() == file.modified.Unix()
}

// copyFromPhone copies a file and hashes it on the way through.
func (s *phoneScan) copyFromPhone(ctx context.Context, session phoneSession, file phoneFile, path string) (*scannedFile, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, &localWriteError{err}
	}
	partial := path + ".part"
	out, err := os.Create(partial)
	if err != nil {
		return nil, &localWriteError{err}
	}
	hash, err := s.fetchComplete(ctx, session, file, out)
	if closeErr := out.Close(); err == nil && closeErr != nil {
		err = &localWriteError{closeErr}
	}
	if err == nil && !IsValidMediaFile(partial) {
		err = fmt.Errorf("%s: %w", file.name, errNotMedia)
	}
	if err != nil {
		_ = os.Remove(partial)
		return nil, err
	}
	if err := finishCopy(path, file); err != nil {
		_ = os.Remove(partial)
		return nil, &localWriteError{err}
	}
	s.rememberContent(file, hash)
	return &scannedFile{source: file, path: path, hash: hash, copied: true}, nil
}

// fetchComplete copies a file and returns its SHA-1. When fewer bytes arrive
// than the phone announced, the copy may have been cut short, so it is repeated.
// Two identical results mean the announced size was wrong, which happens when an
// iPhone converts photos while sending them.
func (s *phoneScan) fetchComplete(ctx context.Context, session phoneSession, file phoneFile, out *os.File) ([]byte, error) {
	var previous []byte
	for {
		if _, err := out.Seek(0, io.SeekStart); err != nil {
			return nil, &localWriteError{err}
		}
		if err := out.Truncate(0); err != nil {
			return nil, &localWriteError{err}
		}
		hasher := sha1.New()
		writer := newBackgroundWriter(io.MultiWriter(out, hasher))
		err := session.fetch(ctx, file, io.MultiWriter(writer, s.meter()))
		if writeErr := writer.close(); writeErr != nil {
			return nil, &localWriteError{writeErr}
		}
		if err != nil {
			return nil, err
		}
		written, err := out.Seek(0, io.SeekCurrent)
		if err != nil {
			return nil, &localWriteError{err}
		}
		hash := hasher.Sum(nil)
		if written >= file.size || bytes.Equal(hash, previous) {
			return hash, nil
		}
		if previous != nil {
			return nil, fmt.Errorf("%s: got %d of %d bytes", file.name, written, file.size)
		}
		previous = hash
	}
}

// phoneCopiesDir holds temporary copies of photos that still need uploading.
func phoneCopiesDir() string { return filepath.Join(appDataDir(), "phone_cache") }

// copyPath keeps the phone's folder name as the parent folder, because "auto
// album" uploads name albums after it.
func (s *phoneScan) copyPath(file phoneFile) string {
	folder := file.dir[strings.LastIndex(file.dir, "/")+1:]
	return filepath.Join(phoneCopiesDir(), shortHash(s.device.ID+"\n"+file.dir), safeFileName(folder), safeFileName(file.name))
}

func removeCopy(path string) {
	_ = os.Remove(path)
}

func shortHash(value string) string {
	sum := sha1.Sum([]byte(value))
	return hex.EncodeToString(sum[:6])
}

// safeFileName makes a name from the phone safe to create on this computer.
func safeFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimRight(name, ". ")
	stem, _, _ := strings.Cut(name, ".")
	switch upper := strings.ToUpper(stem); {
	case name == "":
		return "_"
	case upper == "CON", upper == "PRN", upper == "AUX", upper == "NUL",
		len(upper) == 4 && (strings.HasPrefix(upper, "COM") || strings.HasPrefix(upper, "LPT")) && upper[3] >= '0' && upper[3] <= '9':
		return "_" + name
	}
	return name
}

// check decides whether a file still needs uploading.
func (s *phoneScan) check(ctx context.Context, job scanJob) {
	if ctx.Err() != nil {
		return
	}
	if err := s.prepare(&job.still); err != nil {
		s.logger.Warn("unusable file on phone", "file", job.photo.FileName, "error", err)
		s.count(func() { s.result.Unreadable++ })
		return
	}
	if err := s.prepare(job.video); err != nil {
		job.photo.Size -= job.video.source.size
		job.photo.IsLive = false
		job.photo.liveVideoPath = ""
		job.video = nil
	}
	synced, checked := s.synced(ctx, job.still.hash)
	if synced && job.video != nil && s.upgradeLive {
		var videoChecked bool
		synced, videoChecked = s.synced(ctx, job.video.hash)
		checked = checked && videoChecked
	}
	if ctx.Err() != nil {
		return
	}
	if synced {
		for _, file := range []*scannedFile{&job.still, job.video} {
			if file != nil && file.copied && file.data == nil {
				removeCopy(file.path)
			}
		}
		s.count(func() { s.result.Synced++ })
		return
	}
	if err := errors.Join(s.save(&job.still), s.save(job.video)); err != nil {
		s.stop(err)
		return
	}
	s.count(func() {
		if !checked {
			s.result.Unchecked++
		}
		s.result.Unsynced++
		s.progress.Unsynced++
		s.progress.Photos = append(s.progress.Photos, job.photo)
	})
}

func (s *phoneScan) synced(ctx context.Context, hash []byte) (synced, checked bool) {
	if isHashSynced(s.account, hash) {
		return true, true
	}
	checkCtx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	remote, err := s.isRemote(checkCtx, hash)
	if err != nil {
		s.logger.Debug("could not check photo with Google", "error", err)
		return false, false
	}
	if remote {
		AddHashToSyncCache(s.account, hash)
	}
	return remote, true
}

// count records one finished item.
func (s *phoneScan) count(update func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	update()
	s.progress.Scanned++
}

// startProgressTicker reports progress at a steady, limited rate, however fast
// the scan goes. The returned function sends the final update and stops it.
func (s *phoneScan) startProgressTicker() func() {
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		ticker := time.NewTicker(progressInterval)
		defer ticker.Stop()
		for {
			s.sendProgress()
			select {
			case <-done:
				s.sendProgress()
				return
			case <-ticker.C:
			}
		}
	}()
	return func() {
		close(done)
		<-finished
	}
}

func (s *phoneScan) sendProgress() {
	s.mu.Lock()
	update := s.progress
	update.Synced = s.result.Synced
	update.BytesDone = min(update.BytesDone+min(s.fileDone, s.fileSize), update.BytesTotal)
	update.BytesPerSecond = s.speed.perSecond(s.timing.bytes, time.Now())
	s.progress.Photos = nil
	s.mu.Unlock()
	if update.Photos == nil {
		update.Photos = []PhonePhoto{}
	}
	s.onProgress(update)
}
