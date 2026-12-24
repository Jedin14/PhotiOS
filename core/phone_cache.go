package core

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// appDataDir is where scan results, copied photos and thumbnails are kept.
func appDataDir() string {
	dir := os.Getenv("LOCALAPPDATA")
	if dir == "" {
		dir, _ = os.UserCacheDir()
	}
	if dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "gotohp")
}

// keyLog is a small persistent map. Entries are appended to a text file, so
// recording a photo costs the same no matter how many came before it.
type keyLog struct {
	fileName string

	mu      sync.Mutex
	path    string
	entries map[string]string
}

var (
	// syncedLog holds "account<TAB>sha1" for files known to be in Google Photos.
	syncedLog = &keyLog{fileName: "synced_v2.txt"}
	// contentLog maps a file's identity on the phone to its SHA-1, so that a
	// photo is only ever read over USB once.
	contentLog = &keyLog{fileName: "phone_index_v1.txt"}
)

// load reads the file on first use. It reloads if the data folder changes.
func (l *keyLog) load() {
	path := filepath.Join(appDataDir(), l.fileName)
	if l.entries != nil && l.path == path {
		return
	}
	l.path = path
	l.entries = make(map[string]string)
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if value, key, ok := strings.Cut(scanner.Text(), "\t"); ok {
			l.entries[key] = value
		}
	}
}

func (l *keyLog) get(key string) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.load()
	value, ok := l.entries[key]
	return value, ok
}

func (l *keyLog) put(key, value string) {
	if strings.ContainsAny(key, "\r\n") || strings.ContainsAny(value, "\t\r\n") {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.load()
	if existing, ok := l.entries[key]; ok && existing == value {
		return
	}
	l.entries[key] = value
	if err := os.MkdirAll(filepath.Dir(l.path), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(f, "%s\t%s\n", value, key)
	_ = f.Close()
}

// AddHashToSyncCache records that account already has the file with this SHA-1.
func AddHashToSyncCache(account string, sha1Hash []byte) {
	if account == "" || len(sha1Hash) == 0 {
		return
	}
	syncedLog.put(syncCacheKey(account, sha1Hash), "1")
}

func isHashSynced(account string, sha1Hash []byte) bool {
	_, ok := syncedLog.get(syncCacheKey(account, sha1Hash))
	return ok
}

func syncCacheKey(account string, sha1Hash []byte) string {
	return fmt.Sprintf("%s\t%x", strings.ToLower(account), sha1Hash)
}
