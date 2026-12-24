//go:build windows && !cli

package core

// Phones are read through Windows Portable Devices (WPD), the COM API behind
// the phone icons in File Explorer. It covers iPhones (PTP) and Android phones
// (MTP) alike and needs no helper process.
//
// Method numbers below are positions in each interface's vtable, taken from
// Microsoft's Win32 metadata. They are part of the ABI and never change.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procCoCreateInstance = modOle32.NewProc("CoCreateInstance")
	procCoTaskMemFree    = modOle32.NewProc("CoTaskMemFree")
	procPropVariantClear = modOle32.NewProc("PropVariantClear")
	procGetLogicalDrives = modKernel32.NewProc("GetLogicalDrives")
	procGetDriveType     = modKernel32.NewProc("GetDriveTypeW")
)

const (
	coinitMultithreaded  = 0x0
	clsctxInprocServer   = 0x1
	hresultFalse         = 1
	hresultNotRegistered = 0x80040154
	driveRemovable       = 2
	genericRead          = 0x80000000
	securityImpersonate  = 0x20000
	variantDate          = 7
)

var (
	clsidPortableDeviceManager       = winGUID{0x0af10cec, 0x2ecd, 0x4b92, [8]byte{0x95, 0x81, 0x34, 0xf6, 0xae, 0x06, 0x37, 0xf3}}
	iidPortableDeviceManager         = winGUID{0xa1567595, 0x4c2f, 0x4574, [8]byte{0xa6, 0xfa, 0xec, 0xef, 0x91, 0x7b, 0x9a, 0x40}}
	clsidPortableDeviceFTM           = winGUID{0xf7c0039a, 0x4762, 0x488a, [8]byte{0xb4, 0xb3, 0x76, 0x0e, 0xf9, 0xa1, 0xba, 0x9b}}
	iidPortableDevice                = winGUID{0x625e2df8, 0x6392, 0x4cf0, [8]byte{0x9a, 0xd1, 0x3c, 0xfa, 0x5f, 0x17, 0x77, 0x5c}}
	clsidPortableDeviceValues        = winGUID{0x0c15d503, 0xd017, 0x47ce, [8]byte{0x90, 0x16, 0x7b, 0x3f, 0x97, 0x87, 0x21, 0xcc}}
	iidPortableDeviceValues          = winGUID{0x6848f6f2, 0x3155, 0x4f86, [8]byte{0xb6, 0xf5, 0x26, 0x3e, 0xee, 0xab, 0x31, 0x43}}
	clsidPortableDeviceKeyCollection = winGUID{0xde2d022d, 0x2480, 0x43be, [8]byte{0x97, 0xf0, 0xd1, 0xfa, 0x2c, 0xf9, 0x8f, 0x4f}}
	iidPortableDeviceKeyCollection   = winGUID{0xdada2357, 0xe0ad, 0x492e, [8]byte{0x98, 0xdb, 0xdd, 0x61, 0xc5, 0x3b, 0xa3, 0x53}}

	contentTypeFolder     = winGUID{0x27e2e392, 0xa111, 0x48e0, [8]byte{0xab, 0x0c, 0xe1, 0x77, 0x05, 0xa0, 0x5f, 0x85}}
	contentTypeFunctional = winGUID{0x99ed0160, 0x17ff, 0x4c44, [8]byte{0x9d, 0x98, 0x1d, 0x7a, 0x6f, 0x94, 0x19, 0x21}}

	wpdObject = winGUID{0xef6b490d, 0x5cd8, 0x437a, [8]byte{0xaf, 0xfc, 0xda, 0x8b, 0x60, 0xee, 0x4a, 0x3c}}
	wpdClient = winGUID{0x204d9f0c, 0x2292, 0x4080, [8]byte{0x9f, 0x42, 0x40, 0x66, 0x4e, 0x70, 0xf8, 0x59}}

	keyObjectName        = propertyKey{wpdObject, 4}
	keyObjectContentType = propertyKey{wpdObject, 7}
	keyObjectSize        = propertyKey{wpdObject, 11}
	keyObjectFileName    = propertyKey{wpdObject, 12}
	keyObjectCreated     = propertyKey{wpdObject, 18}
	keyObjectModified    = propertyKey{wpdObject, 19}
	keyClientName        = propertyKey{wpdClient, 2}
	keyClientMajor       = propertyKey{wpdClient, 3}
	keyClientMinor       = propertyKey{wpdClient, 4}
	keyClientRevision    = propertyKey{wpdClient, 5}
	keyClientSecurity    = propertyKey{wpdClient, 8}
	keyClientAccess      = propertyKey{wpdClient, 9}
	keyResourceDefault   = propertyKey{winGUID{0xe81e79be, 0x34f0, 0x41bf, [8]byte{0xb5, 0x3f, 0xf1, 0xa0, 0x6a, 0xe8, 0x78, 0x42}}, 0}
)

type propertyKey struct {
	fmtid winGUID
	pid   uint32
}

// propVariant is a PROPVARIANT, sized for 64-bit Windows.
type propVariant struct {
	vt       uint16
	reserved [3]uint16
	value    uint64
	extra    uint64
}

// comObject is any COM interface pointer.
type comObject struct {
	vtable *[32]uintptr
}

const (
	comRelease = 2

	managerGetDevices   = 3
	managerRefresh      = 4
	managerFriendlyName = 5
	managerDescription  = 6
	managerManufacturer = 7

	deviceOpen    = 3
	deviceContent = 5
	deviceClose   = 8

	contentEnumObjects = 3
	contentProperties  = 4
	contentTransfer    = 5

	enumNext = 3

	propertiesGetValues = 5
	resourcesGetStream  = 5
	streamRead          = 3
	keysAdd             = 5

	valuesGetValue  = 6
	valuesSetString = 7
	valuesGetString = 8
	valuesSetUint32 = 9
	valuesGetUint64 = 14
	valuesGetGUID   = 28
)

// call invokes a COM method. The directive keeps pointer arguments alive and in
// place for the duration of the call.
//
//go:uintptrescapes
func (o *comObject) call(method int, args ...uintptr) uint32 {
	all := make([]uintptr, 0, 8)
	all = append(all, uintptr(unsafe.Pointer(o)))
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(o.vtable[method], all...)
	return uint32(r)
}

func (o *comObject) release() {
	if o != nil {
		o.call(comRelease)
	}
}

func failed(hr uint32) bool { return int32(hr) < 0 }

// createCOM instantiates a COM class. It is a variable so tests can supply a
// simulated phone.
var createCOM = func(clsid, iid *winGUID) (*comObject, uint32) {
	var object *comObject
	r, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(clsid)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&object)),
	)
	return object, uint32(r)
}

// enterCOM prepares the current OS thread for WPD and returns the matching
// cleanup. The caller must have locked the goroutine to its thread.
func enterCOM() func() {
	r, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded)
	if failed(uint32(r)) {
		return func() {}
	}
	return func() { _, _, _ = procCoUninitialize.Call() }
}

// takeString copies a string allocated by COM and frees the original.
func takeString(p *uint16) string {
	if p == nil {
		return ""
	}
	s := utf16PtrToString(p)
	_, _, _ = procCoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
	return s
}

func utf16PtrToString(p *uint16) string {
	n := 0
	for ptr := unsafe.Pointer(p); *(*uint16)(ptr) != 0; n++ {
		ptr = unsafe.Add(ptr, 2)
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

// ---- Detection ----

type windowsLister struct {
	manager  *comObject
	leave    func()
	names    map[string]string // device ID -> display name
	driveMap uint32
	drives   []PhoneDevice
	tick     int
}

func newPhoneLister() (phoneLister, error) {
	l := &windowsLister{leave: enterCOM(), names: make(map[string]string)}
	manager, hr := createCOM(&clsidPortableDeviceManager, &iidPortableDeviceManager)
	if manager == nil || failed(hr) {
		// Memory cards still work, so the lister stays usable.
		if hr == hresultNotRegistered {
			return l, errors.New("Windows is missing its phone support. Install the Media Feature Pack from Settings > Optional features, then restart")
		}
		return l, fmt.Errorf("Windows phone support could not start (0x%08x)", hr)
	}
	l.manager = manager
	return l, nil
}

func (l *windowsLister) close() {
	l.manager.release()
	l.manager = nil
	l.leave()
}

func (l *windowsLister) list() ([]PhoneDevice, error) {
	var devices []PhoneDevice
	if l.manager != nil {
		l.manager.call(managerRefresh)
		ids, err := l.deviceIDs()
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			lower := strings.ToLower(id)
			// USB drives also appear as portable devices; they are handled below.
			if strings.Contains(lower, "wpdbusenum") {
				continue
			}
			kind := PhoneKindAndroid
			if strings.Contains(lower, "vid_05ac") {
				kind = PhoneKindIPhone
			}
			devices = append(devices, PhoneDevice{ID: id, Name: l.name(id, kind), Kind: kind})
		}
	}
	return append(devices, l.removableDrives()...), nil
}

func (l *windowsLister) deviceIDs() ([]string, error) {
	var count uint32
	if hr := l.manager.call(managerGetDevices, 0, uintptr(unsafe.Pointer(&count))); failed(hr) {
		return nil, fmt.Errorf("list devices: 0x%08x", hr)
	}
	if count == 0 {
		return nil, nil
	}
	pointers := make([]*uint16, count)
	if hr := l.manager.call(managerGetDevices, uintptr(unsafe.Pointer(&pointers[0])), uintptr(unsafe.Pointer(&count))); failed(hr) {
		return nil, fmt.Errorf("list devices: 0x%08x", hr)
	}
	ids := make([]string, 0, count)
	for i, p := range pointers {
		if id := takeString(p); id != "" && i < int(count) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (l *windowsLister) name(id, kind string) string {
	if name := l.names[id]; name != "" {
		return name
	}
	name := ""
	for _, method := range []int{managerFriendlyName, managerDescription, managerManufacturer} {
		if name = strings.TrimSpace(l.deviceText(method, id)); name != "" {
			break
		}
	}
	if name == "" {
		name = "Android phone"
		if kind == PhoneKindIPhone {
			name = "Apple iPhone"
		}
		return name // not remembered: Windows may still be reading the real name
	}
	l.names[id] = name
	return name
}

func (l *windowsLister) deviceText(method int, id string) string {
	idPtr, err := syscall.UTF16PtrFromString(id)
	if err != nil {
		return ""
	}
	var length uint32
	if hr := l.manager.call(method, uintptr(unsafe.Pointer(idPtr)), 0, uintptr(unsafe.Pointer(&length))); failed(hr) || length == 0 || length > 4096 {
		return ""
	}
	buffer := make([]uint16, length+1)
	if hr := l.manager.call(method, uintptr(unsafe.Pointer(idPtr)), uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&length))); failed(hr) {
		return ""
	}
	return syscall.UTF16ToString(buffer)
}

// removableDrives finds cards and cameras with a DCIM folder. Drives are only
// touched when one is added or removed, or occasionally, so idle card readers
// can sleep.
func (l *windowsLister) removableDrives() []PhoneDevice {
	r, _, _ := procGetLogicalDrives.Call()
	drives := uint32(r)
	l.tick++
	if drives == l.driveMap && l.tick%8 != 0 {
		return l.drives
	}
	l.driveMap = drives
	l.drives = nil
	for i := range 26 {
		if drives&(1<<i) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		rootPtr, _ := syscall.UTF16PtrFromString(root)
		if t, _, _ := procGetDriveType.Call(uintptr(unsafe.Pointer(rootPtr))); t != driveRemovable {
			continue
		}
		dcim := root + "DCIM"
		if info, err := os.Stat(dcim); err == nil && info.IsDir() {
			l.drives = append(l.drives, PhoneDevice{ID: dcim, Name: "Memory card (" + root[:2] + ")", Kind: PhoneKindStorage})
		}
	}
	return l.drives
}

// ---- Reading ----

type portableSession struct {
	apple      bool
	device     *comObject
	content    *comObject
	properties *comObject
	resources  *comObject
	listKeys   *comObject
	leave      func()
	buffer     []byte
	// unreadable counts folders that could not be opened during list.
	unreadable int
}

// openPortableDevice connects to a phone. The session belongs to the calling OS
// thread until close.
func openPortableDevice(device PhoneDevice) (phoneSession, error) {
	runtime.LockOSThread()
	leave := enterCOM()
	s := &portableSession{
		apple: device.Kind == PhoneKindIPhone,
		leave: func() { leave(); runtime.UnlockOSThread() },
	}
	if err := s.open(device.ID); err != nil {
		s.close()
		return nil, err
	}
	return s, nil
}

func (s *portableSession) open(id string) error {
	client, hr := createCOM(&clsidPortableDeviceValues, &iidPortableDeviceValues)
	if client == nil || failed(hr) {
		return fmt.Errorf("prepare phone connection: 0x%08x", hr)
	}
	defer client.release()
	appName, _ := syscall.UTF16PtrFromString("PhotiOS")
	client.call(valuesSetString, uintptr(unsafe.Pointer(&keyClientName)), uintptr(unsafe.Pointer(appName)))
	client.call(valuesSetUint32, uintptr(unsafe.Pointer(&keyClientMajor)), 1)
	client.call(valuesSetUint32, uintptr(unsafe.Pointer(&keyClientMinor)), 0)
	client.call(valuesSetUint32, uintptr(unsafe.Pointer(&keyClientRevision)), 0)
	client.call(valuesSetUint32, uintptr(unsafe.Pointer(&keyClientSecurity)), securityImpersonate)
	// Read-only access: nothing on the phone can be changed or deleted.
	client.call(valuesSetUint32, uintptr(unsafe.Pointer(&keyClientAccess)), genericRead)

	if s.device, hr = createCOM(&clsidPortableDeviceFTM, &iidPortableDevice); s.device == nil || failed(hr) {
		return fmt.Errorf("prepare phone connection: 0x%08x", hr)
	}
	idPtr, err := syscall.UTF16PtrFromString(id)
	if err != nil {
		return err
	}
	if hr = s.device.call(deviceOpen, uintptr(unsafe.Pointer(idPtr)), uintptr(unsafe.Pointer(client))); failed(hr) {
		return fmt.Errorf("%w: open 0x%08x", errPhoneLocked, hr)
	}
	if hr = s.device.call(deviceContent, uintptr(unsafe.Pointer(&s.content))); failed(hr) || s.content == nil {
		return fmt.Errorf("read phone contents: 0x%08x", hr)
	}
	if hr = s.content.call(contentProperties, uintptr(unsafe.Pointer(&s.properties))); failed(hr) || s.properties == nil {
		return fmt.Errorf("read phone contents: 0x%08x", hr)
	}
	if hr = s.content.call(contentTransfer, uintptr(unsafe.Pointer(&s.resources))); failed(hr) || s.resources == nil {
		return fmt.Errorf("read phone contents: 0x%08x", hr)
	}
	if s.listKeys, hr = createCOM(&clsidPortableDeviceKeyCollection, &iidPortableDeviceKeyCollection); s.listKeys == nil || failed(hr) {
		return fmt.Errorf("prepare phone connection: 0x%08x", hr)
	}
	// Asking for just these fields is much quicker than fetching every property.
	for _, key := range []*propertyKey{
		&keyObjectName, &keyObjectFileName, &keyObjectContentType,
		&keyObjectSize, &keyObjectModified, &keyObjectCreated,
	} {
		s.listKeys.call(keysAdd, uintptr(unsafe.Pointer(key)))
	}
	return nil
}

func (s *portableSession) close() {
	for _, object := range []*comObject{s.listKeys, s.resources, s.properties, s.content} {
		object.release()
	}
	if s.device != nil {
		s.device.call(deviceClose)
		s.device.release()
	}
	s.leave()
}

type portableObject struct {
	id       string
	name     string
	folder   bool
	size     int64
	modified time.Time
}

// androidPhotoFolders are the top-level folders Android keeps pictures in.
var androidPhotoFolders = map[string]bool{"dcim": true, "pictures": true}

func (s *portableSession) list(ctx context.Context, found func(count int)) ([]phoneFile, error) {
	storages, err := s.children(ctx, "DEVICE")
	if err != nil {
		return nil, err
	}
	var files []phoneFile
	entries := 0
	for _, storage := range storages {
		if !storage.folder {
			continue
		}
		top, err := s.children(ctx, storage.id)
		if err != nil {
			return nil, err
		}
		entries += len(top)
		for _, object := range top {
			if !s.apple && (!object.folder || !androidPhotoFolders[strings.ToLower(object.name)]) {
				continue
			}
			if err := s.collect(ctx, object, storage.name, 0, &files, found); err != nil {
				return nil, err
			}
		}
	}
	if s.unreadable > 0 {
		return files, &unreadableFoldersError{count: s.unreadable}
	}
	if entries == 0 {
		return nil, errPhoneLocked
	}
	return files, nil
}

func (s *portableSession) collect(ctx context.Context, object portableObject, dir string, depth int, files *[]phoneFile, found func(int)) error {
	if strings.HasPrefix(object.name, ".") || depth > 8 {
		return nil
	}
	if !object.folder {
		if isSupportedByGooglePhotos(object.name) {
			*files = append(*files, phoneFile{id: object.id, dir: dir, name: object.name, size: object.size, modified: object.modified})
			if found != nil {
				found(len(*files))
			}
		}
		return nil
	}
	path := dir + "/" + object.name
	err := s.eachChild(ctx, object.id, func(child portableObject) error {
		return s.collect(ctx, child, path, depth+1, files, found)
	})
	if err != nil && ctx.Err() == nil {
		// One bad folder should not hide the photos in all the others.
		s.unreadable++
		return nil
	}
	return err
}

func (s *portableSession) children(ctx context.Context, parent string) ([]portableObject, error) {
	var objects []portableObject
	err := s.eachChild(ctx, parent, func(object portableObject) error {
		objects = append(objects, object)
		return nil
	})
	return objects, err
}

func (s *portableSession) eachChild(ctx context.Context, parent string, visit func(portableObject) error) error {
	parentPtr, err := syscall.UTF16PtrFromString(parent)
	if err != nil {
		return err
	}
	var enum *comObject
	if hr := s.content.call(contentEnumObjects, 0, uintptr(unsafe.Pointer(parentPtr)), 0, uintptr(unsafe.Pointer(&enum))); failed(hr) || enum == nil {
		return fmt.Errorf("open folder on phone: 0x%08x", hr)
	}
	defer enum.release()

	ids := make([]*uint16, 64)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		clear(ids)
		var fetched uint32
		hr := enum.call(enumNext, uintptr(len(ids)), uintptr(unsafe.Pointer(&ids[0])), uintptr(unsafe.Pointer(&fetched)))
		if failed(hr) {
			return fmt.Errorf("read folder on phone: 0x%08x", hr)
		}
		// Take every string first so that none leaks if visiting stops early.
		batch := make([]string, 0, fetched)
		for _, p := range ids[:min(int(fetched), len(ids))] {
			batch = append(batch, takeString(p))
		}
		for _, id := range batch {
			if err := ctx.Err(); err != nil {
				return err
			}
			object, ok := s.describe(id)
			if !ok {
				continue
			}
			if err := visit(object); err != nil {
				return err
			}
		}
		if hr == hresultFalse || fetched == 0 {
			return nil
		}
	}
}

// describe reads one object's name, type, size and date.
func (s *portableSession) describe(id string) (portableObject, bool) {
	object := portableObject{id: id}
	idPtr, err := syscall.UTF16PtrFromString(id)
	if err != nil {
		return object, false
	}
	var values *comObject
	hr := s.properties.call(propertiesGetValues, uintptr(unsafe.Pointer(idPtr)), uintptr(unsafe.Pointer(s.listKeys)), uintptr(unsafe.Pointer(&values)))
	if failed(hr) || values == nil {
		return object, false
	}
	defer values.release()

	var contentType winGUID
	values.call(valuesGetGUID, uintptr(unsafe.Pointer(&keyObjectContentType)), uintptr(unsafe.Pointer(&contentType)))
	object.folder = contentType == contentTypeFolder || contentType == contentTypeFunctional

	// The file name carries the extension; the plain name may not.
	if object.name = getString(values, &keyObjectFileName); object.name == "" {
		object.name = getString(values, &keyObjectName)
	}
	var size uint64
	if hr := values.call(valuesGetUint64, uintptr(unsafe.Pointer(&keyObjectSize)), uintptr(unsafe.Pointer(&size))); !failed(hr) && size <= math.MaxInt64 {
		object.size = int64(size)
	}
	if object.modified = getDate(values, &keyObjectModified); object.modified.IsZero() {
		object.modified = getDate(values, &keyObjectCreated)
	}
	return object, object.name != ""
}

func getString(values *comObject, key *propertyKey) string {
	var p *uint16
	if hr := values.call(valuesGetString, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&p))); failed(hr) {
		return ""
	}
	return takeString(p)
}

func getDate(values *comObject, key *propertyKey) time.Time {
	var v propVariant
	if hr := values.call(valuesGetValue, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&v))); failed(hr) {
		return time.Time{}
	}
	defer func() { _, _, _ = procPropVariantClear.Call(uintptr(unsafe.Pointer(&v))) }()
	if v.vt != variantDate {
		return time.Time{}
	}
	return variantTime(math.Float64frombits(v.value))
}

// variantTime converts a VT_DATE, which counts local days since 30 Dec 1899.
func variantTime(days float64) time.Time {
	if math.IsNaN(days) || days < 1 || days > 200000 {
		return time.Time{}
	}
	whole, fraction := math.Modf(days)
	seconds := int(math.Round(fraction * 86400))
	return time.Date(1899, 12, 30+int(whole), 0, 0, seconds, 0, time.Local)
}

func (s *portableSession) localPath(phoneFile) string { return "" }

func (s *portableSession) fetch(ctx context.Context, file phoneFile, w io.Writer) error {
	idPtr, err := syscall.UTF16PtrFromString(file.id)
	if err != nil {
		return err
	}
	var optimal uint32
	var stream *comObject
	hr := s.resources.call(resourcesGetStream,
		uintptr(unsafe.Pointer(idPtr)), uintptr(unsafe.Pointer(&keyResourceDefault)), 0,
		uintptr(unsafe.Pointer(&optimal)), uintptr(unsafe.Pointer(&stream)))
	if failed(hr) || stream == nil {
		return fmt.Errorf("open %s on phone: 0x%08x", filepath.Base(file.name), hr)
	}
	defer stream.release()

	size := int(min(max(optimal, 256<<10), 4<<20))
	if len(s.buffer) != size {
		s.buffer = make([]byte, size)
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		var n uint32
		hr := stream.call(streamRead, uintptr(unsafe.Pointer(&s.buffer[0])), uintptr(len(s.buffer)), uintptr(unsafe.Pointer(&n)))
		if failed(hr) {
			return fmt.Errorf("read %s from phone: 0x%08x", filepath.Base(file.name), hr)
		}
		if n == 0 {
			return nil
		}
		if _, err := w.Write(s.buffer[:min(int(n), len(s.buffer))]); err != nil {
			return &localWriteError{err}
		}
	}
}
