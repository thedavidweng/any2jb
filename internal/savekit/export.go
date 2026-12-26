package savekit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
)

type exportManifestEntry struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// exportManifest is the identity and integrity record the pull leaves in every
// export folder. The folder stays verifiable after the session ends.
type exportManifest struct {
	ProgramID string                `json:"programId"`
	TitleID   string                `json:"titleId"`
	UID       string                `json:"uid"`
	Archive   string                `json:"archive"`
	Space     int                   `json:"space"`
	Type      int                   `json:"type"`
	Rank      int                   `json:"rank"`
	Index     int                   `json:"index"`
	Files     int                   `json:"files"`
	Bytes     int64                 `json:"bytes"`
	Partial   bool                  `json:"partial"`
	Failed    []any                 `json:"failed"`
	Entries   []exportManifestEntry `json:"entries"`
}

// VerifyExport re-checks a saved export against its own manifest: complete,
// every recorded file present with its size and SHA-256, and no unrecorded,
// special or escaping files. A failed check means the export cannot be trusted
// as a backup; it is kept for diagnosis, never silently repaired.
func VerifyExport(dir string) error {
	_, err := verifyAndLoadExport(dir)
	return err
}

func verifyAndLoadExport(dir string) (exportManifest, error) {
	return verifyAndLoadExportWithCheck(dir, nil)
}

func verifyAndLoadExportWithCheck(dir string, check func(exportManifest) error) (exportManifest, error) {
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return exportManifest{}, err
	}
	m, err := parseExportManifest(data)
	if err != nil {
		return exportManifest{}, err
	}
	if m.Partial || len(m.Failed) > 0 {
		return exportManifest{}, errors.New("the save export is partial; it is not a verified backup")
	}
	if len(m.Entries) != m.Files || m.Files < 0 || m.Files > 65536 {
		return exportManifest{}, errors.New("the save export manifest is incomplete")
	}
	if check != nil {
		if err := check(m); err != nil {
			return exportManifest{}, err
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return exportManifest{}, err
	}
	defer root.Close()
	seen := make(map[string]int, len(m.Entries))
	names := make([]string, len(m.Entries))
	var declaredTotal int64
	for i := range m.Entries {
		entry := &m.Entries[i]
		name, err := safeExportPath(entry.Path)
		if err != nil {
			return exportManifest{}, err
		}
		if _, ok := seen[name]; ok {
			return exportManifest{}, fmt.Errorf("the save export manifest repeats a file: %s", name)
		}
		seen[name] = i + 1
		names[i] = name
		if len(entry.Path) != len(name)+1 || entry.Path[0] != '/' || entry.Path[1:] != name {
			entry.Path = "/" + name
		}
		if entry.Size > 0 {
			declaredTotal += entry.Size
		}
	}
	err = walkExportTree(dir, func(relative string, entry fs.DirEntry) error {
		if entry.IsDir() {
			return nil
		}
		if entry.Type().IsRegular() {
			if relative == "manifest.json" {
				return nil
			}
			index, ok := seen[relative]
			if !ok {
				return fmt.Errorf("the save export contains a file missing from its manifest: %s", relative)
			}
			if index > 0 {
				seen[relative] = -index
			}
			return nil
		}
		if _, ok := seen[relative]; ok {
			return nil
		}
		return fmt.Errorf("the save export contains a link or special file: %s", relative)
	})
	if err != nil {
		return exportManifest{}, err
	}
	for _, name := range names {
		if seen[name] < 0 {
			continue
		}
		if _, err := root.Lstat(name); err != nil {
			return exportManifest{}, err
		}
		return exportManifest{}, fmt.Errorf("the save export contains an invalid file: %s", name)
	}
	sizes := make([]int64, len(names))
	digests, err := hashRootFiles(root, names, declaredTotal, sizes, m.Entries)
	if err != nil {
		return exportManifest{}, err
	}
	var total int64
	for i, digest := range digests {
		entry := &m.Entries[i]
		if sizes[i] != entry.Size || entry.Size < 0 {
			return exportManifest{}, fmt.Errorf("the save export contains an invalid file: %s", names[i])
		}
		if digest != entry.SHA256 {
			return exportManifest{}, fmt.Errorf("the save export failed SHA-256 verification: %s", names[i])
		}
		total += sizes[i]
	}
	if total != m.Bytes {
		return exportManifest{}, errors.New("the save export byte count differs from its manifest")
	}
	return m, nil
}

func hashRootFiles(root *os.Root, names []string, total int64, sizes []int64, limitEntries []exportManifestEntry) ([]string, error) {
	digests := make([]string, len(names))
	workers := 1
	if len(names) >= 8 && total >= 256<<10 {
		workers = min(runtime.GOMAXPROCS(0), 4)
		if workers > len(names) {
			workers = len(names)
		}
	}
	if workers == 1 {
		worker := acquireHashWorker()
		defer releaseHashWorker(worker)
		h := &worker.hash
		buf := worker.buf
		for i, name := range names {
			setExportHashLimit(h, limitEntries, i)
			digest, err := hashRootFile(root, name, h, buf)
			if err != nil {
				return nil, exportHashError(err, name)
			}
			digests[i] = digest
			if sizes != nil {
				sizes[i] = h.bytes
			}
		}
		return digests, nil
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	errs := make([]error, len(names))
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			worker := acquireHashWorker()
			defer releaseHashWorker(worker)
			h := &worker.hash
			buf := worker.buf
			for {
				i := int(next.Add(1) - 1)
				if i >= len(names) {
					return
				}
				setExportHashLimit(h, limitEntries, i)
				digest, err := hashRootFile(root, names[i], h, buf)
				if err != nil {
					errs[i] = exportHashError(err, names[i])
				} else {
					digests[i] = digest
					if sizes != nil {
						sizes[i] = h.bytes
					}
				}
			}
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return digests, nil
}

type exportHashWorker struct {
	hash exportHash
	buf  []byte
}

var exportHashWorkerPool = sync.Pool{
	New: func() any {
		return &exportHashWorker{
			hash: exportHash{Hash: sha256.New(), limit: -1},
			buf:  make([]byte, 32<<10),
		}
	},
}

func acquireHashWorker() *exportHashWorker {
	return exportHashWorkerPool.Get().(*exportHashWorker)
}

func releaseHashWorker(worker *exportHashWorker) {
	worker.hash.Reset()
	worker.hash.limit = -1
	exportHashWorkerPool.Put(worker)
}

type exportHash struct {
	hash.Hash
	bytes   int64
	limit   int64
	sum     [sha256.Size]byte
	encoded [sha256.Size * 2]byte
	source  hashSource
}

func (h *exportHash) Write(p []byte) (int, error) {
	if h.limit >= 0 && h.bytes+int64(len(p)) > h.limit {
		return 0, errExportSizeExceeded
	}
	n, err := h.Hash.Write(p)
	h.bytes += int64(n)
	return n, err
}

func (h *exportHash) Reset() {
	h.Hash.Reset()
	h.bytes = 0
}

var errExportSizeExceeded = errors.New("the save export file exceeds its manifest size")

func setExportHashLimit(h *exportHash, entries []exportManifestEntry, index int) {
	h.limit = -1
	if entries != nil {
		h.limit = max(entries[index].Size, 0)
	}
}

func exportHashError(err error, name string) error {
	if errors.Is(err, errExportSizeExceeded) {
		return fmt.Errorf("the save export contains an invalid file: %s", name)
	}
	return err
}

type hashSource struct {
	file *os.File
}

func (source *hashSource) Read(p []byte) (int, error) {
	return source.file.Read(p)
}

func hashRootFile(root *os.Root, name string, h hash.Hash, buf []byte) (string, error) {
	file, err := root.Open(name)
	if err != nil {
		return "", err
	}
	h.Reset()
	var reader io.Reader
	if exportHash, ok := h.(*exportHash); ok {
		exportHash.source.file = file
		reader = &exportHash.source
	} else {
		reader = struct{ io.Reader }{file}
	}
	_, copyErr := io.CopyBuffer(h, reader, buf)
	closeErr := file.Close()
	if errors.Is(copyErr, errExportSizeExceeded) && closeErr == nil {
		return "", errExportSizeExceeded
	}
	if copyErr != nil || closeErr != nil {
		return "", errors.Join(copyErr, closeErr)
	}
	if exportHash, ok := h.(*exportHash); ok {
		exportHash.Sum(exportHash.sum[:0])
		hex.Encode(exportHash.encoded[:], exportHash.sum[:])
		return string(exportHash.encoded[:]), nil
	}
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	var encoded [sha256.Size * 2]byte
	hex.Encode(encoded[:], sum[:])
	return string(encoded[:]), nil
}

func walkExportTree(dir string, walk func(string, fs.DirEntry) error) error {
	return walkExportTreeAt(dir, "", walk)
}

func walkExportTreeAt(dir, relativeDir string, walk func(string, fs.DirEntry) error) error {
	full := dir
	if relativeDir != "" {
		if !validWalkRelativeDir(relativeDir) {
			return fmt.Errorf("the scanned tree contains an unsafe directory: %s", relativeDir)
		}
		full = filepath.Join(dir, filepath.FromSlash(relativeDir))
	}
	entries, err := os.ReadDir(full)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if relativeDir != "" {
			name = relativeDir + "/" + name
		}
		err := walk(name, entry)
		if err == fs.SkipDir && entry.IsDir() {
			continue
		}
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if err := walkExportTreeAt(dir, name, walk); err != nil {
				return err
			}
		}
	}
	return nil
}

func validWalkRelativeDir(path string) bool {
	for part := range strings.SplitSeq(path, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func parseExportManifest(data []byte) (exportManifest, error) {
	var m exportManifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&m); err != nil {
		return exportManifest{}, fmt.Errorf("the save export manifest is unreadable: %w", err)
	}
	return m, nil
}

func safeExportPath(value string) (string, error) {
	if !strings.HasPrefix(value, "/") || strings.Contains(value, "\\") {
		return "", fmt.Errorf("the save manifest contains an unsafe path: %q", value)
	}
	name := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(filepath.FromSlash(value))), "/")
	if name == "" || name == "." || name == "manifest.json" || strings.HasPrefix(name, "../") ||
		strings.Contains(name, "/../") {
		return "", fmt.Errorf("the save manifest contains an unsafe path: %q", value)
	}
	return name, nil
}
