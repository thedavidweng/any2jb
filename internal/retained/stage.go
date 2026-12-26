package retained

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/thedavidweng/any2jb/internal/manifest"
)

// StageOptions configures the verified private stage of pinned tool sources.
// A call without SourceRoot stages nothing.
type StageOptions struct {
	Support, Version, SourceRoot string
	Bundled                      bool
	Manifest                     *manifest.Manifest
	Components                   []string
}

const (
	stageRecord        = `{"source":"developer-staged","redistributable":false}`
	bundledStageRecord = `{"source":"bundled","redistributable":true}`
	streamBufferSize   = 32 * 1024
)

type (
	streamingReader struct{ io.Reader }
	streamingWriter struct{ io.Writer }
)

func hashFileStreaming(r *streamingReader, h hash.Hash, buf []byte, sum *[sha256.Size]byte) error {
	h.Reset()
	if _, err := io.CopyBuffer(h, r, buf); err != nil {
		return err
	}
	h.Sum(sum[:0])
	return nil
}

func copyFileStreaming(w *streamingWriter, r *streamingReader, buf []byte) error {
	_, err := io.CopyBuffer(w, r, buf)
	return err
}

func sha256HexNibble(c byte) byte {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	default:
		return 0xff
	}
}

func decodeSHA256Hex(value string) ([sha256.Size]byte, bool) {
	var out [sha256.Size]byte
	if len(value) != sha256.Size*2 {
		return out, false
	}
	for i := range out {
		hi, lo := sha256HexNibble(value[i*2]), sha256HexNibble(value[i*2+1])
		if hi == 0xff || lo == 0xff {
			return out, false
		}
		out[i] = hi<<4 | lo
	}
	return out, true
}

func componentStageDir(root string, c manifest.Component) string {
	if c.Source.StageAs != "" {
		return filepath.Join(root, "tools", filepath.FromSlash(c.Source.StageAs))
	}
	return filepath.Join(root, "tools", c.ID)
}

type toolVerifyState struct {
	root         *os.Root
	buf          []byte
	verifiedDirs map[string]bool
	reader       *streamingReader
	hasher       hash.Hash
}

func newToolVerifyState(root string) (*toolVerifyState, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	return &toolVerifyState{
		root:         dir,
		buf:          make([]byte, streamBufferSize),
		verifiedDirs: map[string]bool{},
		reader:       &streamingReader{},
		hasher:       sha256.New(),
	}, nil
}

func (s *toolVerifyState) close() {
	_ = s.root.Close()
}

func (s *toolVerifyState) openArtifact(name string) (*os.File, error) {
	if !fs.ValidPath(name) || strings.Contains(name, `\`) {
		return nil, errors.New("invalid relative artifact path")
	}
	parts := strings.Split(name, "/")
	for i := range parts {
		prefix := path.Join(parts[:i+1]...)
		last := i == len(parts)-1
		if !last && s.verifiedDirs[prefix] {
			continue
		}
		info, err := s.root.Lstat(prefix)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("symlink artifact path")
		}
		if last {
			if !info.Mode().IsRegular() {
				return nil, errors.New("artifact is not a regular file")
			}
		} else {
			if !info.IsDir() {
				return nil, errors.New("artifact path component is not a directory")
			}
			s.verifiedDirs[prefix] = true
		}
	}
	return s.root.Open(name)
}

func (s *toolVerifyState) streamVerify(name, digest string, capture bool) ([]byte, error) {
	f, err := s.openArtifact(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s.reader.Reader = f
	var sum [sha256.Size]byte
	var data bytes.Buffer
	if capture {
		s.hasher.Reset()
		if info, statErr := f.Stat(); statErr == nil && info.Size() >= 0 && info.Size() <= 1<<31 {
			data.Grow(int(info.Size()))
		}
		if _, err := io.CopyBuffer(io.MultiWriter(&data, s.hasher), s.reader, s.buf); err != nil {
			return nil, err
		}
		s.hasher.Sum(sum[:0])
	} else if err := hashFileStreaming(s.reader, s.hasher, s.buf, &sum); err != nil {
		return nil, err
	}
	want, ok := decodeSHA256Hex(digest)
	if !ok || sum != want {
		return nil, errors.New("SHA-256 mismatch or missing digest")
	}
	if capture {
		return data.Bytes(), nil
	}
	return nil, nil
}

func verifyToolFileStream(s *toolVerifyState, component, name, digest string, capture bool) ([]byte, error) {
	data, err := s.streamVerify(name, digest, capture)
	if err != nil {
		return nil, &manifest.IntegrityError{Component: component, Path: name, Err: err}
	}
	return data, nil
}

func parseToolInventory(format string, inventory []byte) (map[string]string, error) {
	recorded := map[string]string{}
	switch format {
	case "sha256sums":
		for _, line := range strings.Split(strings.TrimSuffix(string(inventory), "\n"), "\n") {
			digest, name, ok := strings.Cut(line, "  ")
			if _, duplicate := recorded[name]; !ok || duplicate {
				return nil, errors.New("invalid or duplicate SHA256SUMS entry")
			}
			recorded[name] = digest
		}
	case "source-manifest":
		var document struct{ Files map[string]string }
		if err := json.Unmarshal(inventory, &document); err != nil || len(document.Files) == 0 {
			return nil, errors.New("invalid source manifest inventory")
		}
		recorded = document.Files
	default:
		return nil, fmt.Errorf("unsupported inventory format %q", format)
	}
	return recorded, nil
}

func refuseUnrecordedToolFiles(state *toolVerifyState, c manifest.Component, files []string) error {
	if c.Source.Directory == "" {
		return nil
	}
	err := fs.WalkDir(state.root.FS(), c.Source.Directory, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("non-regular tool source file: %s", name)
		}
		if _, found := slices.BinarySearch(files, name); !found {
			return fmt.Errorf("unrecorded tool source file: %s", name)
		}
		return nil
	})
	if err != nil {
		return &manifest.IntegrityError{Component: c.ID, Path: c.Source.Directory, Err: err}
	}
	return nil
}

func toolSourceFilesStreaming(m *manifest.Manifest, root, id string) ([]string, error) {
	c, err := m.ToolComponent(id)
	if err != nil {
		return nil, err
	}
	state, err := newToolVerifyState(root)
	if err != nil {
		return nil, &manifest.IntegrityError{Component: id, Path: c.Path, Err: err}
	}
	defer state.close()
	files := []string{c.Path}
	if c.Source.Format == "selected-files" {
		if _, err := verifyToolFileStream(state, id, c.Path, c.SHA256, false); err != nil {
			return nil, err
		}
		if !fs.ValidPath(c.Source.Directory) || strings.Contains(c.Source.Directory, `\`) {
			return nil, &manifest.IntegrityError{Component: id, Path: c.Source.Directory, Err: errors.New("invalid tool source directory")}
		}
		if len(c.Source.Extra) != c.Source.Files {
			return nil, &manifest.IntegrityError{Component: id, Path: c.Path, Err: errors.New("recorded file count differs from the selected file set")}
		}
	} else {
		var recorded map[string]string
		if c.Source.Format == "embedded" {
			if len(c.Source.Embedded) == 0 {
				return nil, &manifest.IntegrityError{Component: id, Path: c.Path, Err: errors.New("empty embedded inventory")}
			}
			recorded = c.Source.Embedded
			if _, ok := recorded[c.Path]; !ok {
				return nil, &manifest.IntegrityError{Component: id, Path: c.Path, Err: errors.New("component anchor missing from its embedded inventory")}
			}
		} else {
			inventory, err := verifyToolFileStream(state, id, c.Path, c.SHA256, true)
			if err != nil {
				return nil, err
			}
			recorded, err = parseToolInventory(c.Source.Format, inventory)
			if err != nil {
				return nil, &manifest.IntegrityError{Component: id, Path: c.Path, Err: err}
			}
		}
		if len(recorded) != c.Source.Files {
			return nil, &manifest.IntegrityError{Component: id, Path: c.Path, Err: errors.New("inventory size differs from the recorded file count")}
		}
		if c.Source.Directory != "" && (!fs.ValidPath(c.Source.Directory) || strings.Contains(c.Source.Directory, `\`)) {
			return nil, &manifest.IntegrityError{Component: id, Path: c.Source.Directory, Err: errors.New("invalid tool source directory")}
		}
		for name, digest := range recorded {
			if !fs.ValidPath(name) || strings.ContainsAny(name, "\\\r") {
				return nil, &manifest.IntegrityError{Component: id, Path: c.Path, Err: fmt.Errorf("invalid inventory entry %q", name)}
			}
			full := name
			if c.Source.Format != "embedded" {
				full = path.Join(c.Source.Directory, name)
			}
			if _, err := verifyToolFileStream(state, id, full, digest, false); err != nil {
				return nil, err
			}
			files = append(files, full)
		}
	}
	for name, digest := range c.Source.Extra {
		if !fs.ValidPath(name) || strings.ContainsAny(name, "\\\r") {
			return nil, &manifest.IntegrityError{Component: id, Path: c.Path, Err: fmt.Errorf("invalid recorded file %q", name)}
		}
		if _, err := verifyToolFileStream(state, id, name, digest, false); err != nil {
			return nil, err
		}
		files = append(files, name)
	}
	slices.Sort(files)
	files = slices.Compact(files)
	if c.Source.Format != "selected-files" {
		if err := refuseUnrecordedToolFiles(state, c, files); err != nil {
			return nil, err
		}
	}
	return files, nil
}

func verifyToolSourceStreaming(m *manifest.Manifest, root, id string) error {
	_, err := toolSourceFilesStreaming(m, root, id)
	return err
}

// StageTools verifies each requested tool source in SourceRoot, copies
// exactly its recorded files into a private stage, and verifies the copy again.
// It returns the stage root, the components that verified, and the failures of
// the others; a partial stage leaves the rest unavailable rather than guessed.
func StageTools(o StageOptions) (string, []string, error) {
	if !o.Bundled && (o.SourceRoot == "" || len(o.Components) == 0) {
		return "", nil, nil
	}
	if o.Bundled && len(o.Components) > 0 && o.SourceRoot == "" {
		return "", nil, nil
	}
	if o.Manifest == nil || o.Version == "" || filepath.Base(o.Version) != o.Version {
		return "", nil, errors.New("tool staging requires a canonical manifest and app version")
	}
	root := filepath.Join(o.Support, "tools", o.Version)
	if err := os.MkdirAll(filepath.Join(root, "tools"), 0o700); err != nil {
		return "", nil, err
	}
	record := stageRecord
	if o.Bundled {
		record = bundledStageRecord
	}
	if err := os.WriteFile(filepath.Join(root, "stage.json"), []byte(record), 0o600); err != nil {
		return "", nil, err
	}
	var staged []string
	var failures error
	for _, id := range o.Components {
		c, err := o.Manifest.ToolComponent(id)
		if err != nil {
			failures = errors.Join(failures, err)
			continue
		}
		dest := componentStageDir(root, c)
		if err := stageComponent(o, dest, id); err != nil {
			// A shared destination keeps its other components; only an own
			// destination is removed on failure.
			if c.Source.StageAs == "" {
				failures = errors.Join(failures, fmt.Errorf("%s: %w", id, err), os.RemoveAll(dest))
			} else {
				failures = errors.Join(failures, fmt.Errorf("%s: %w", id, err))
			}
			continue
		}
		staged = append(staged, id)
	}
	return root, staged, failures
}

func stageComponent(o StageOptions, dest, id string) error {
	if err := verifyToolSourceStreaming(o.Manifest, dest, id); err == nil {
		return nil
	}
	files, err := toolSourceFilesStreaming(o.Manifest, o.SourceRoot, id)
	if err != nil {
		return err
	}
	c, err := o.Manifest.ToolComponent(id)
	if err != nil {
		return err
	}
	if c.Source.StageAs == "" {
		if err := os.RemoveAll(dest); err != nil {
			return err
		}
	} else {
		// A staged-as component shares its destination: remove only the files
		// it records before rewriting them.
		for _, name := range files {
			if err := os.Remove(filepath.Join(dest, filepath.FromSlash(name))); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	buf := make([]byte, streamBufferSize)
	reader := &streamingReader{}
	writer := &streamingWriter{}
	madeDirs := map[string]struct{}{}
	for _, name := range files {
		in, err := os.Open(filepath.Join(o.SourceRoot, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		target := filepath.Join(dest, filepath.FromSlash(name))
		dir := filepath.Dir(target)
		if _, ok := madeDirs[dir]; !ok {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				in.Close()
				return err
			}
			madeDirs[dir] = struct{}{}
		}
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o400)
		if err != nil {
			in.Close()
			return err
		}
		reader.Reader = in
		writer.Writer = out
		copyErr := copyFileStreaming(writer, reader, buf)
		if err := errors.Join(copyErr, out.Close(), in.Close()); err != nil {
			return err
		}
	}
	// The copy is what a tool process will require, so verify it, not the source.
	return verifyToolSourceStreaming(o.Manifest, dest, id)
}

// VerifyStagedComponents re-verifies previously staged optional tool components
// in toolRoot without touching the network or modifying the stage.
func VerifyStagedComponents(toolRoot string, m *manifest.Manifest, ids []string) []string {
	if toolRoot == "" || m == nil {
		return nil
	}
	var verified []string
	for _, id := range ids {
		c, err := m.ToolComponent(id)
		if err != nil || !c.Distribution.Permitted() {
			continue
		}
		if verifyToolSourceStreaming(m, componentStageDir(toolRoot, c), id) == nil {
			verified = append(verified, id)
		}
	}
	return verified
}
