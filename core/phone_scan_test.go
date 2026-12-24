//go:build !cli

package core

import (
	"bytes"
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakePhone is an in-memory phone that counts how often it is read.
type fakePhone struct {
	mu        sync.Mutex
	files     []phoneFile
	locked    int // number of attempts that find the phone locked
	broken    map[string]bool
	short     map[string][]int // lengths at which reads of a file stop early
	reads     int
	order     []string
	onRead    func(reads int)
	unplugged bool
}

func (p *fakePhone) open(PhoneDevice) (phoneSession, error) { return p, nil }
func (p *fakePhone) close()                                 {}
func (p *fakePhone) localPath(phoneFile) string             { return "" }

func (p *fakePhone) list(context.Context, func(int)) ([]phoneFile, error) {
	if p.locked > 0 {
		p.locked--
		return nil, errPhoneLocked
	}
	return p.files, nil
}

func (p *fakePhone) fetch(_ context.Context, file phoneFile, w io.Writer) error {
	p.mu.Lock()
	p.reads++
	p.order = append(p.order, file.name)
	reads := p.reads
	p.mu.Unlock()
	if p.onRead != nil {
		p.onRead(reads)
	}
	if p.unplugged || p.broken[file.name] {
		return errors.New("device not functioning")
	}
	data := fakeContent(file)
	if cuts := p.short[file.name]; len(cuts) > 0 {
		data, p.short[file.name] = data[:cuts[0]], cuts[1:]
	}
	_, err := w.Write(data)
	return err
}

func fakeContent(file phoneFile) []byte {
	repeat := 200
	if strings.HasPrefix(file.name, "BIG") {
		repeat = 1 + maxMemoryFile/len(file.dir+file.name+"|")
	}
	data := bytes.Repeat([]byte(file.dir+file.name+"|"), repeat)
	copy(data, []byte{0xFF, 0xD8, 0xFF, 0xE0})
	return data
}

func fakeHash(file phoneFile) string {
	sum := sha1.Sum(fakeContent(file))
	return string(sum[:])
}

func photo(dir, name string, day int) phoneFile {
	file := phoneFile{id: dir + "/" + name, dir: dir, name: name, modified: time.Date(2026, 12, day, 10, 0, 0, 0, time.Local)}
	file.size = int64(len(fakeContent(file)))
	return file
}

type scanRun struct {
	last   PhoneScanProgress
	result PhoneScanResult
	photos []PhonePhoto
	phases []string
}

func (r scanRun) names() []string {
	names := make([]string, len(r.photos))
	for i, p := range r.photos {
		names[i] = p.FileName
	}
	sort.Strings(names)
	return names
}

func runScan(t *testing.T, ctx context.Context, phone *fakePhone, remote map[string]bool, adjust func(*phoneScan)) scanRun {
	t.Helper()
	var run scanRun
	scan := &phoneScan{
		id:        7,
		device:    PhoneDevice{ID: "fake", Kind: PhoneKindIPhone},
		logger:    slog.New(slog.DiscardHandler),
		open:      phone.open,
		connected: func() bool { return !phone.unplugged },
		isRemote:  func(_ context.Context, hash []byte) (bool, error) { return remote[string(hash)], nil },
		account:   "me@example.com",
		onProgress: func(p PhoneScanProgress) {
			run.last = p
			run.photos = append(run.photos, p.Photos...)
			if len(run.phases) == 0 || run.phases[len(run.phases)-1] != p.Phase {
				run.phases = append(run.phases, p.Phase)
			}
		},
		unlockRetry:    150 * time.Millisecond,
		unlockPatience: 5 * time.Second,
	}
	if adjust != nil {
		adjust(scan)
	}
	run.result = scan.run(ctx)
	return run
}

func TestScanReadsEachPhotoOnlyOnce(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	synced, fresh := photo("DCIM/100APPLE", "IMG_0001.JPG", 1), photo("DCIM/100APPLE", "IMG_0002.JPG", 2)
	phone := &fakePhone{files: []phoneFile{synced, fresh}}
	remote := map[string]bool{fakeHash(synced): true}

	first := runScan(t, t.Context(), phone, remote, nil)
	if first.result.Problem != "" || first.result.Synced != 1 || first.result.Unsynced != 1 || first.result.Total != 2 {
		t.Fatalf("unexpected result: %+v", first.result)
	}
	if got := first.names(); !slices.Equal(got, []string{"IMG_0002.JPG"}) {
		t.Fatalf("photos = %v", got)
	}

	// The photo to upload is a faithful copy that keeps its date and folder name.
	path := first.photos[0].Path
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, fakeContent(fresh)) {
		t.Fatalf("copy differs from phone (%v)", err)
	}
	if info, _ := os.Stat(path); !info.ModTime().Equal(fresh.modified) {
		t.Errorf("copy lost its date: %v", info.ModTime())
	}
	if filepath.Base(filepath.Dir(path)) != "100APPLE" {
		t.Errorf("auto album name lost: %s", path)
	}
	// Copies of photos that are already uploaded are not left behind.
	left := 0
	_ = filepath.WalkDir(phoneCopiesDir(), func(_ string, d os.DirEntry, _ error) error {
		if d != nil && !d.IsDir() {
			left++
		}
		return nil
	})
	if left != 1 {
		t.Errorf("%d copies on disk, want 1", left)
	}

	second := runScan(t, t.Context(), phone, remote, nil)
	if phone.reads != 2 {
		t.Errorf("phone read %d times over two scans, want 2", phone.reads)
	}
	if second.result.Synced != 1 || second.result.Unsynced != 1 {
		t.Errorf("second scan: %+v", second.result)
	}

	// What one account has says nothing about another.
	other := runScan(t, t.Context(), phone, nil, func(s *phoneScan) { s.account = "you@example.com" })
	if other.result.Unsynced != 2 {
		t.Errorf("other account: %+v", other.result)
	}
}

func TestScanWaitsForUnlock(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	phone := &fakePhone{files: []phoneFile{photo("DCIM/a", "1.JPG", 1)}, locked: 3}
	run := runScan(t, t.Context(), phone, nil, nil)
	if run.result.Problem != "" || run.result.Unsynced != 1 {
		t.Fatalf("result: %+v", run.result)
	}
	if !slices.Contains(run.phases, "waiting") {
		t.Errorf("user was never told to unlock the phone: %v", run.phases)
	}

	phone.locked = 1000
	run = runScan(t, t.Context(), phone, nil, func(s *phoneScan) { s.unlockPatience = 300 * time.Millisecond })
	if run.result.Problem != scanProblemLocked {
		t.Errorf("problem = %q, want locked", run.result.Problem)
	}
}

func TestScanStopsCleanly(t *testing.T) {
	var files []phoneFile
	for i := range 28 {
		files = append(files, photo("DCIM/a", string(rune('A'+i))+".JPG", i+1))
	}

	t.Run("cancelled", func(t *testing.T) {
		t.Setenv("LOCALAPPDATA", t.TempDir())
		ctx, cancel := context.WithCancelCause(t.Context())
		phone := &fakePhone{files: files, onRead: func(n int) {
			if n == 5 {
				cancel(errScanCancelled)
			}
		}}
		run := runScan(t, ctx, phone, nil, nil)
		if run.result.Problem != scanProblemCancelled || phone.reads > 6 {
			t.Errorf("problem %q after %d reads", run.result.Problem, phone.reads)
		}
	})

	t.Run("unplugged", func(t *testing.T) {
		t.Setenv("LOCALAPPDATA", t.TempDir())
		phone := &fakePhone{files: files}
		phone.onRead = func(n int) { phone.unplugged = n > 10 }
		run := runScan(t, t.Context(), phone, nil, nil)
		if run.result.Problem != scanProblemDisconnected {
			t.Errorf("problem = %q", run.result.Problem)
		}
		if len(run.photos) != 10 {
			t.Errorf("%d photos kept, want the 10 read before unplugging", len(run.photos))
		}
	})

	t.Run("unreadable photos are skipped", func(t *testing.T) {
		t.Setenv("LOCALAPPDATA", t.TempDir())
		phone := &fakePhone{files: files, broken: map[string]bool{}}
		for i := range 8 {
			phone.broken[files[i+3].name] = true
		}
		run := runScan(t, t.Context(), phone, nil, nil)
		if run.result.Problem != "" || run.result.Unreadable != 8 || run.result.Unsynced != 20 {
			t.Errorf("result: %+v", run.result)
		}
		if run.last.Scanned != 28 || run.last.Synced != 0 {
			t.Errorf("unreadable photos shown as backed up: %+v", run.last)
		}
	})
}

func TestScanReportsPhotosItCouldNotCheck(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	phone := &fakePhone{files: []phoneFile{photo("DCIM/a", "1.JPG", 1)}}
	run := runScan(t, t.Context(), phone, nil, func(s *phoneScan) {
		s.isRemote = func(context.Context, []byte) (bool, error) { return false, errors.New("offline") }
	})
	if run.result.Unchecked != 1 || run.result.Unsynced != 1 {
		t.Errorf("result: %+v", run.result)
	}
}

func TestScanNeverDeletesFromACard(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	card := t.TempDir()
	good := photo(card, "good.JPG", 1)
	for name, data := range map[string][]byte{
		"good.JPG":    fakeContent(good),
		"damaged.JPG": bytes.Repeat([]byte("not a photo "), 200),
	} {
		if err := os.WriteFile(filepath.Join(card, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := runScan(t, t.Context(), &fakePhone{}, map[string]bool{fakeHash(good): true}, func(s *phoneScan) {
		s.device = PhoneDevice{ID: card, Kind: PhoneKindStorage}
		s.open = openPhone
	})
	if run.result.Synced != 1 || run.result.Unreadable != 1 {
		t.Errorf("result: %+v", run.result)
	}
	if entries, _ := os.ReadDir(card); len(entries) != 2 {
		t.Fatalf("scan removed files from the card: %v", entries)
	}
}

func TestScanUploadsLivePhotoWithItsVideo(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	still, video := photo("DCIM/a", "IMG_1.HEIC", 1), photo("DCIM/a", "IMG_1.MOV", 1)
	phone := &fakePhone{files: []phoneFile{still, video}}
	run := runScan(t, t.Context(), phone, nil, func(s *phoneScan) { s.pairLive = true })
	if len(run.photos) != 1 || !run.photos[0].IsLive {
		t.Fatalf("photos: %+v", run.photos)
	}
	service := &IPhoneService{photos: map[string]PhonePhoto{run.photos[0].Path: run.photos[0]}}
	paths, missing := service.UploadPaths([]string{run.photos[0].Path, `C:\Windows\secret.jpg`})
	if len(paths) != 2 || missing != 0 || filepath.Ext(paths[1]) != ".MOV" {
		t.Errorf("upload paths: %v, %d missing", paths, missing)
	}
	if err := os.Remove(run.photos[0].Path); err != nil {
		t.Fatal(err)
	}
	if paths, missing = service.UploadPaths([]string{run.photos[0].Path}); len(paths) != 0 || missing != 1 {
		t.Errorf("after removal: %v, %d missing", paths, missing)
	}

	// A photo is still offered when only its video cannot be read.
	t.Setenv("LOCALAPPDATA", t.TempDir())
	phone.broken = map[string]bool{video.name: true}
	run = runScan(t, t.Context(), phone, nil, func(s *phoneScan) { s.pairLive = true })
	if len(run.photos) != 1 || run.photos[0].IsLive || run.result.Unreadable != 0 {
		t.Errorf("photo lost with its video: %+v %+v", run.photos, run.result)
	}
}

func TestScanRejectsCopiesCutShort(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	files := []phoneFile{photo("DCIM/a", "hiccup.JPG", 1), photo("DCIM/a", "converted.JPG", 2), photo("DCIM/a", "flaky.JPG", 3)}
	files[1].size += 500 // the phone overstates the size of photos it converts
	phone := &fakePhone{files: files, short: map[string][]int{"hiccup.JPG": {1500}, "flaky.JPG": {1500, 1600}}}
	run := runScan(t, t.Context(), phone, nil, nil)
	if got := run.names(); !slices.Equal(got, []string{"converted.JPG", "hiccup.JPG"}) || run.result.Unreadable != 1 {
		t.Fatalf("photos %v, result %+v", got, run.result)
	}
	for _, p := range run.photos {
		if data, _ := os.ReadFile(p.Path); !bytes.Equal(data, fakeContent(files[map[string]int{"hiccup.JPG": 0, "converted.JPG": 1}[p.FileName]])) {
			t.Errorf("%s is incomplete", p.FileName)
		}
	}
}

func TestGroupPhoneFiles(t *testing.T) {
	files := []phoneFile{
		photo("DCIM/100APPLE", "IMG_0001.JPG", 1),
		photo("DCIM/100APPLE", "IMG_0001.HEIC", 1),
		photo("DCIM/100APPLE", "IMG_0001.MOV", 1),
		photo("DCIM/100APPLE", "IMG_0002.MOV", 3),
		photo("DCIM/101APPLE", "IMG_0001.HEIC", 2), // same name, different photo
	}
	names := func(items []scanItem) (out []string) {
		for _, item := range items {
			out = append(out, item.file.dir[5:]+"/"+item.file.name)
		}
		return out
	}

	items := groupPhoneFiles(files, PhoneKindIPhone, true)
	want := []string{"100APPLE/IMG_0002.MOV", "101APPLE/IMG_0001.HEIC", "100APPLE/IMG_0001.HEIC"}
	if got := names(items); !slices.Equal(got, want) {
		t.Errorf("iPhone: got %v, want newest first %v", got, want)
	}
	if items[2].video == nil || items[2].video.name != "IMG_0001.MOV" {
		t.Errorf("Live Photo lost its video: %+v", items[2])
	}

	android := []phoneFile{photo("DCIM/Camera", "20261201.jpg", 1), photo("DCIM/Camera", "20261201.mov", 1)}
	if got := groupPhoneFiles(android, PhoneKindAndroid, true); len(got) != 2 {
		t.Errorf("Android: video taken for a Live Photo: %v", names(got))
	}
}

func TestSafeFileName(t *testing.T) {
	for in, want := range map[string]string{
		"IMG_0001.HEIC":  "IMG_0001.HEIC",
		`..\..\evil.jpg`: ".._.._evil.jpg",
		"a:b?.jpg":       "a_b_.jpg",
		"con.jpg":        "_con.jpg",
		"...":            "_",
		"Kamera ":        "Kamera",
	} {
		if got := safeFileName(in); got != want {
			t.Errorf("safeFileName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDetectorIgnoresBriefDropouts(t *testing.T) {
	var changes []int
	d := NewPhoneDetector(nil, func(s PhoneState) { changes = append(changes, len(s.Devices)) })
	iphone, pixel := PhoneDevice{ID: "a", Name: "iPhone"}, PhoneDevice{ID: "b", Name: "Pixel"}

	d.update([]PhoneDevice{iphone}, "")
	d.update([]PhoneDevice{iphone, pixel}, "")
	d.update([]PhoneDevice{pixel}, "") // iPhone resets after "Trust"
	d.update([]PhoneDevice{pixel, iphone}, "")
	if !slices.Equal(changes, []int{1, 2}) {
		t.Fatalf("changes = %v, want [1 2]", changes)
	}
	for range missesBeforeGone {
		d.update([]PhoneDevice{pixel}, "")
	}
	if _, ok := d.Device("a"); ok || !slices.Equal(changes, []int{1, 2, 1}) {
		t.Errorf("unplugged iPhone still listed; changes = %v", changes)
	}
}

func TestScanReadsLargeVideosLast(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	big := photo("DCIM/a", "BIG.MOV", 9)
	phone := &fakePhone{files: []phoneFile{photo("DCIM/a", "old.JPG", 1), big, photo("DCIM/a", "new.JPG", 5)}}
	run := runScan(t, t.Context(), phone, nil, nil)
	if want := []string{"new.JPG", "old.JPG", "BIG.MOV"}; !slices.Equal(phone.order, want) {
		t.Errorf("read order %v, want %v", phone.order, want)
	}
	if run.result.Unsynced != 3 || run.last.BytesDone != run.last.BytesTotal || run.last.LargeLeft != 0 {
		t.Errorf("result %+v, progress %+v", run.result, run.last)
	}
	for _, p := range run.photos {
		if p.FileName != big.name {
			continue
		}
		if data, _ := os.ReadFile(p.Path); !bytes.Equal(data, fakeContent(big)) {
			t.Error("large file copied incorrectly")
		}
	}
	report, _ := os.ReadFile(filepath.Join(appDataDir(), "last_scan.txt"))
	if !strings.Contains(string(report), "3 new") || strings.Contains(string(report), "MOV") {
		t.Errorf("report: %s", report)
	}
}

func TestScanKeepsBackedUpPhotosOffTheDisk(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	file := photo("DCIM/a", "1.JPG", 1)
	run := runScan(t, t.Context(), &fakePhone{files: []phoneFile{file}}, map[string]bool{fakeHash(file): true}, nil)
	if run.result.Synced != 1 {
		t.Fatalf("result: %+v", run.result)
	}
	if _, err := os.Stat(phoneCopiesDir()); !os.IsNotExist(err) {
		t.Error("a photo that was already backed up was written to disk")
	}
}

func TestScanStopsWhenPhotosCannotBeSaved(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	if err := os.MkdirAll(appDataDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	// A file where the folder should be makes every save fail, like a full disk.
	if err := os.WriteFile(phoneCopiesDir(), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var files []phoneFile
	for i := range 200 {
		files = append(files, photo("DCIM/a", fmt.Sprintf("%03d.JPG", i), 1+i%28))
	}
	phone := &fakePhone{files: files, onRead: func(int) { time.Sleep(time.Millisecond) }}
	run := runScan(t, t.Context(), phone, nil, nil)
	if run.result.Problem != scanProblemSave || run.result.Detail == "" || phone.reads == len(files) {
		t.Errorf("result %+v after %d reads", run.result, phone.reads)
	}
}

func TestByteBudgetWaitsForRoom(t *testing.T) {
	budget := newByteBudget(10)
	if err := budget.acquire(t.Context(), 8); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(20*time.Millisecond, func() { budget.release(8) })
	start := time.Now()
	if err := budget.acquire(t.Context(), 5); err != nil || time.Since(start) < 15*time.Millisecond {
		t.Errorf("did not wait for room: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if err := budget.acquire(ctx, 6); err == nil {
		t.Error("acquired more than the budget")
	}
}

func TestLooksConverted(t *testing.T) {
	var files []phoneFile
	for i := range 30 {
		files = append(files, photo("DCIM/a", fmt.Sprintf("IMG_%d.JPG", i), 1))
	}
	if !looksConverted(files) || looksConverted(files[:5]) || looksConverted(append(files, photo("DCIM/a", "IMG_99.HEIC", 1))) {
		t.Error("wrong guess about converted photos")
	}
}
