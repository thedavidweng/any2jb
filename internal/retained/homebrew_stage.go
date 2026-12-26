package retained

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
)

type homebrewRuntimeHash struct {
	path        string
	dir         string
	base        string
	digest      [sha256.Size]byte
	digestValid bool
}

type homebrewRuntimeExpectedFile struct {
	dir         string
	base        string
	digest      [sha256.Size]byte
	digestValid bool
	index       int
}

type homebrewRuntimeManifestEntry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type homebrewRuntimeManifest struct {
	LockSHA256        string                         `json:"lockSha256"`
	FontAdapterSHA256 string                         `json:"fontAdapterSha256"`
	Files             []homebrewRuntimeManifestEntry `json:"files"`
}

// VerifyHomebrewRuntime checks a prepared portable runtime against the
// manifest the pinned prepare script wrote: the exact recorded file set, every
// digest, and the recorded lock and font-adapter digests. Symlinks, extra
// files and drift fail; the runtime is what homebrew children execute.
func VerifyHomebrewRuntime(dir, lockSHA256, adapterSHA256 string) error {
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return err
	}
	document := &homebrewRuntimeManifest{}
	if err := json.Unmarshal(data, document); err != nil || len(document.Files) == 0 {
		return errors.New("invalid homebrew runtime manifest")
	}
	if document.LockSHA256 != lockSHA256 || document.FontAdapterSHA256 != adapterSHA256 {
		return errors.New("the homebrew runtime was prepared from different pinned inputs")
	}
	expected := make([]homebrewRuntimeExpectedFile, len(document.Files))
	for index, file := range document.Files {
		if !fs.ValidPath(file.Path) {
			return fmt.Errorf("invalid homebrew runtime entry %q", file.Path)
		}
		dir, base := path.Split(file.Path)
		if dir != "" {
			dir = dir[:len(dir)-1]
		}
		digest, digestValid := decodeSHA256Hex(file.SHA256)
		expected[index] = homebrewRuntimeExpectedFile{dir: dir, base: base, digest: digest, digestValid: digestValid, index: index}
	}
	slices.SortFunc(expected, compareHomebrewRuntimeExpected)
	for i := 1; i < len(expected); i++ {
		if compareHomebrewRuntimeExpected(expected[i-1], expected[i]) == 0 {
			return fmt.Errorf("invalid homebrew runtime entry %q", document.Files[expected[i].index].Path)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	found := make([]bool, len(document.Files))
	hashes := make([]homebrewRuntimeHash, 0, len(document.Files))
	if err := scanHomebrewRuntimeDir(root, "", expected, document, found, &hashes); err != nil {
		return err
	}
	slices.SortFunc(hashes, compareHomebrewRuntimeHash)
	if err := verifyHomebrewRuntimeFiles(root, hashes); err != nil {
		return err
	}
	for index, file := range document.Files {
		if !found[index] {
			return fmt.Errorf("missing homebrew runtime file: %s", file.Path)
		}
	}
	return nil
}

func verifyHomebrewRuntimeFiles(root *os.Root, files []homebrewRuntimeHash) error {
	workers := 1
	if len(files) >= 8 {
		workers = min(runtime.GOMAXPROCS(0), 4, len(files))
	}
	if workers == 1 {
		reader := &streamingReader{}
		hasher := sha256.New()
		buf := make([]byte, streamBufferSize)
		var sum [sha256.Size]byte
		return verifyHomebrewRuntimeRange(root, files, reader, hasher, buf, &sum)
	}
	chunk := (len(files) + workers - 1) / workers
	failures := make([]error, workers)
	var wg sync.WaitGroup
	for worker := range workers {
		start := worker * chunk
		end := min(start+chunk, len(files))
		if start >= end {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			reader := &streamingReader{}
			hasher := sha256.New()
			buf := make([]byte, streamBufferSize)
			var sum [sha256.Size]byte
			failures[worker] = verifyHomebrewRuntimeRange(root, files[start:end], reader, hasher, buf, &sum)
		}()
	}
	wg.Wait()
	for _, err := range failures {
		if err != nil {
			return err
		}
	}
	return nil
}

func compareHomebrewRuntimeExpected(a, b homebrewRuntimeExpectedFile) int {
	if cmp := strings.Compare(a.dir, b.dir); cmp != 0 {
		return cmp
	}
	return strings.Compare(a.base, b.base)
}

func compareHomebrewRuntimeHash(a, b homebrewRuntimeHash) int {
	if cmp := strings.Compare(a.dir, b.dir); cmp != 0 {
		return cmp
	}
	return strings.Compare(a.base, b.base)
}

func scanHomebrewRuntimeDir(root *os.Root, dir string, expected []homebrewRuntimeExpectedFile, document *homebrewRuntimeManifest, found []bool, hashes *[]homebrewRuntimeHash) error {
	openName := dir
	if openName == "" {
		openName = "."
	}
	handle, err := root.Open(openName)
	if err != nil {
		return err
	}
	entries, readErr := handle.ReadDir(-1)
	closeErr := handle.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return err
	}
	slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			if err := scanHomebrewRuntimeDir(root, joinHomebrewRuntimePath(dir, name), expected, document, found, hashes); err != nil {
				return err
			}
			continue
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("non-regular homebrew runtime file: %s", joinHomebrewRuntimePath(dir, name))
		}
		if dir == "" && name == "manifest.json" {
			continue
		}
		fileIndex, ok := slices.BinarySearchFunc(expected, homebrewRuntimeExpectedFile{dir: dir, base: name}, compareHomebrewRuntimeExpected)
		if !ok {
			return fmt.Errorf("unrecorded homebrew runtime file: %s", joinHomebrewRuntimePath(dir, name))
		}
		file := expected[fileIndex]
		found[file.index] = true
		*hashes = append(*hashes, homebrewRuntimeHash{path: document.Files[file.index].Path, dir: dir, base: name, digest: file.digest, digestValid: file.digestValid})
	}
	return nil
}

func joinHomebrewRuntimePath(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}

func verifyHomebrewRuntimeRange(root *os.Root, files []homebrewRuntimeHash, reader *streamingReader, hasher hash.Hash, buf []byte, sum *[sha256.Size]byte) error {
	var child *os.Root
	childDir := ""
	closeChild := func() error {
		if child == nil {
			return nil
		}
		err := child.Close()
		child = nil
		childDir = ""
		return err
	}
	for _, file := range files {
		if file.dir != childDir {
			if err := closeChild(); err != nil {
				return err
			}
			if file.dir != "" {
				var err error
				child, err = root.OpenRoot(file.dir)
				if err != nil {
					return err
				}
				childDir = file.dir
			}
		}
		fileRoot := child
		if file.dir == "" {
			fileRoot = root
		}
		if err := verifyHomebrewRuntimeFile(fileRoot, reader, hasher, buf, sum, file); err != nil {
			_ = closeChild()
			return err
		}
	}
	return closeChild()
}

func verifyHomebrewRuntimeFile(root *os.Root, reader *streamingReader, hasher hash.Hash, buf []byte, sum *[sha256.Size]byte, file homebrewRuntimeHash) error {
	handle, err := root.Open(file.base)
	if err != nil {
		return err
	}
	reader.Reader = handle
	hashErr := hashFileStreaming(reader, hasher, buf, sum)
	closeErr := handle.Close()
	if err := errors.Join(hashErr, closeErr); err != nil {
		return err
	}
	if !file.digestValid || *sum != file.digest {
		return fmt.Errorf("changed homebrew runtime file: %s", file.path)
	}
	return nil
}

// CheckHomebrewRuntime verifies an already-prepared portable homebrew runtime
// against the staged homebrew-runtime lock and font adapter without invoking
// python3 or touching the network. It returns "" when absent or unverified.
func CheckHomebrewRuntime(toolRoot string) string {
	out, lock, adapter, err := homebrewRuntimePaths(toolRoot)
	if err != nil {
		return ""
	}
	if VerifyHomebrewRuntime(out, lock, adapter) != nil {
		return ""
	}
	return out
}

func homebrewRuntimePaths(toolRoot string) (out, lock, adapter string, err error) {
	if toolRoot == "" {
		return "", "", "", errors.New("missing tool root")
	}
	inputs := filepath.Join(toolRoot, "tools", "homebrew-runtime")
	hasher := sha256.New()
	buf := make([]byte, streamBufferSize)
	reader := &streamingReader{}
	digest := func(name string) (string, error) {
		handle, err := os.Open(filepath.Join(inputs, filepath.FromSlash(name)))
		if err != nil {
			return "", err
		}
		reader.Reader = handle
		var sum [sha256.Size]byte
		hashErr := hashFileStreaming(reader, hasher, buf, &sum)
		closeErr := handle.Close()
		if err := errors.Join(hashErr, closeErr); err != nil {
			return "", err
		}
		var hexBuf [sha256.Size * 2]byte
		hex.Encode(hexBuf[:], sum[:])
		return string(hexBuf[:]), nil
	}
	lock, err = digest("packaging/homebrew-runtime.lock.json")
	if err != nil {
		return "", "", "", err
	}
	adapter, err = digest("packaging/homebrew/sitecustomize.py")
	if err != nil {
		return "", "", "", err
	}
	versionRoot := filepath.Dir(toolRoot)
	out = filepath.Join(versionRoot, "homebrew-runtime", "homebrew")
	return out, lock, adapter, nil
}

// StageHomebrewRuntime prepares the pinned portable runtime from the staged
// homebrew-runtime inputs, unless the prepared output already verifies against
// them. It returns the prepared root, or "" without a source stage.
func StageHomebrewRuntime(o StageOptions, toolRoot string, staged []string) (string, error) {
	return StageHomebrewRuntimeContext(context.Background(), o, toolRoot, staged)
}

// StageHomebrewRuntimeContext prepares the pinned portable runtime with
// cancellation support for on-demand installation.
func StageHomebrewRuntimeContext(ctx context.Context, o StageOptions, toolRoot string, staged []string) (string, error) {
	if o.SourceRoot == "" || !slices.Contains(staged, "homebrew-runtime") {
		return "", nil
	}
	out, lock, adapter, err := homebrewRuntimePaths(toolRoot)
	if err != nil {
		return "", err
	}
	if VerifyHomebrewRuntime(out, lock, adapter) == nil {
		return out, nil
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		return "", errors.New("python3 is required to prepare the staged homebrew runtime")
	}
	if err := os.RemoveAll(out); err != nil {
		return "", err
	}
	inputs := filepath.Join(toolRoot, "tools", "homebrew-runtime")
	versionRoot := filepath.Dir(toolRoot)
	downloads := filepath.Join(versionRoot, "homebrew-runtime", "downloads")
	if err := os.MkdirAll(downloads, 0o700); err != nil {
		return "", err
	}
	prepare := exec.CommandContext(ctx, python, filepath.Join(inputs, "scripts", "prepare-homebrew-runtime.py"),
		"--output", out, "--downloads", downloads)
	if err := prepare.Run(); err != nil {
		return "", fmt.Errorf("the staged homebrew runtime preparation failed: %w", err)
	}
	if err := VerifyHomebrewRuntime(out, lock, adapter); err != nil {
		return "", err
	}
	return out, nil
}
