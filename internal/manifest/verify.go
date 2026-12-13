package manifest

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

const maxDecompressedComponentBytes = 64 << 20

const verifyBufferSize = 32 * 1024

type onlyReader struct{ r io.Reader }

func (o onlyReader) Read(p []byte) (int, error) { return o.r.Read(p) }

// IntegrityError identifies the component that must not be executed or sent.
// Unwrap preserves filesystem errors, including os.ErrNotExist.
type IntegrityError struct {
	Component string
	Path      string
	Err       error
}

func (e *IntegrityError) Error() string {
	return fmt.Sprintf("integrity check for %s (%s): %v", e.Component, e.Path, e.Err)
}

func (e *IntegrityError) Unwrap() error { return e.Err }

type verifyState struct {
	root         *os.Root
	buf          []byte
	verifiedDirs map[string]bool
}

func newVerifyState(root string) (*verifyState, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	return &verifyState{root: dir, buf: make([]byte, verifyBufferSize), verifiedDirs: map[string]bool{}}, nil
}

func (s *verifyState) close() {
	_ = s.root.Close()
}

func (s *verifyState) openArtifact(name string) (*os.File, error) {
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

func verifyFileStream(s *verifyState, component, name, digest string) ([]byte, error) {
	data, err := s.streamVerify(name, digest, false)
	if err != nil {
		return nil, &IntegrityError{Component: component, Path: name, Err: err}
	}
	return data, nil
}

func verifyGzipFileStream(s *verifyState, component, name, digest string) ([]byte, error) {
	data, err := s.streamVerify(name, digest, true)
	if err != nil {
		return nil, &IntegrityError{Component: component, Path: name, Err: err}
	}
	return data, nil
}

func (s *verifyState) streamVerify(name, digest string, gzipped bool) ([]byte, error) {
	f, err := s.openArtifact(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var src io.Reader = f
	var gz *gzip.Reader
	if gzipped {
		gz, err = gzip.NewReader(f)
		if err != nil {
			return nil, err
		}
		gz.Multistream(false)
		src = io.LimitReader(gz, maxDecompressedComponentBytes+1)
	}
	h := sha256.New()
	var data bytes.Buffer
	if !gzipped {
		if info, statErr := f.Stat(); statErr == nil && info.Size() >= 0 && info.Size() <= 1<<31 {
			data.Grow(int(info.Size()))
		}
	}
	_, copyErr := io.CopyBuffer(io.MultiWriter(&data, h), onlyReader{src}, s.buf)
	if gzipped {
		closeErr := gz.Close()
		if copyErr == nil && data.Len() > maxDecompressedComponentBytes {
			copyErr = errors.New("compressed artifact exceeds size limit")
		}
		if copyErr == nil {
			copyErr = closeErr
		}
	}
	if copyErr != nil {
		return nil, copyErr
	}
	want, decodeErr := hex.DecodeString(digest)
	var got, wantArray [32]byte
	copy(got[:], h.Sum(nil))
	if decodeErr == nil && len(want) == sha256.Size {
		copy(wantArray[:], want)
	}
	if decodeErr != nil || len(want) != sha256.Size || got != wantArray || digest != hex.EncodeToString(got[:]) {
		return nil, errors.New("SHA-256 mismatch or missing digest")
	}
	return data.Bytes(), nil
}

func readFile(root, name string) ([]byte, error) {
	s, err := newVerifyState(root)
	if err != nil {
		return nil, err
	}
	defer s.close()
	f, err := s.openArtifact(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

func verifyFile(root, component, name, digest string) ([]byte, error) {
	s, err := newVerifyState(root)
	if err != nil {
		return nil, &IntegrityError{Component: component, Path: name, Err: err}
	}
	defer s.close()
	return verifyFileStream(s, component, name, digest)
}

func verifyGzipFile(root, component, name, digest string) ([]byte, error) {
	s, err := newVerifyState(root)
	if err != nil {
		return nil, &IntegrityError{Component: component, Path: name, Err: err}
	}
	defer s.close()
	return verifyGzipFileStream(s, component, name, digest)
}

// Read returns the recorded artifact's verified bytes. Never read a component's
// file separately: an unverified second read may differ from the checked one.
func (m *Manifest) Read(root, componentID string) ([]byte, error) {
	if i := m.componentByID(componentID); i >= 0 {
		c := m.Components[i]
		data, err := verifyFile(root, componentID, c.Path, c.SHA256)
		if err != nil && c.PackagedGzip != "" && errors.Is(err, os.ErrNotExist) {
			if gzData, gzErr := verifyGzipFile(root, componentID, c.PackagedGzip, c.SHA256); gzErr == nil || !errors.Is(gzErr, os.ErrNotExist) {
				return gzData, gzErr
			}
		}
		return data, err
	}
	return nil, &IntegrityError{Component: componentID, Err: errors.New("component is not recorded")}
}

// ReadAt verifies and reads a recorded component at an explicit relative path
// inside root (used when source resource overlays add a platform prefix).
func (m *Manifest) ReadAt(root, componentID, relPath string) ([]byte, error) {
	if i := m.componentByID(componentID); i >= 0 {
		c := m.Components[i]
		if c.PackagedGzip != "" && (relPath == c.PackagedGzip || c.ResourcePlatform != "" && relPath == c.ResourcePlatform+"/"+c.PackagedGzip) {
			return verifyGzipFile(root, componentID, relPath, c.SHA256)
		}
		return verifyFile(root, componentID, relPath, c.SHA256)
	}
	return nil, &IntegrityError{Component: componentID, Path: relPath, Err: errors.New("component is not recorded")}
}

// Verify checks one recorded artifact, including helpers. Unknown IDs and
// artifacts without a pinned digest fail closed.
func (m *Manifest) Verify(root, componentID string) error {
	_, err := m.Read(root, componentID)
	return err
}
