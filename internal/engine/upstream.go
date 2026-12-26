package engine

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/thedavidweng/any2jb/internal/manifest"
	"github.com/thedavidweng/any2jb/internal/nativehelper"
)

// FetchReferenceArchive downloads the pinned mac2jb archive into cache when
// absent and verifies its SHA-256 digest before returning its path.
func FetchReferenceArchive(ctx context.Context, cache string, m *manifest.Manifest) (string, error) {
	ref, err := m.ReferenceInfo()
	if err != nil {
		return "", err
	}
	wantURL := "https://codeload.github.com/cpypwn/mac2jb/tar.gz/" + ref.Revision
	if ref.Upstream != "https://github.com/cpypwn/mac2jb" || ref.Archive != wantURL || len(ref.ArchiveSHA256) != 64 {
		return "", errors.New("unapproved upstream reference archive")
	}
	if err := privateDir(cache); err != nil {
		return "", err
	}
	archivePath := filepath.Join(cache, "mac2jb-"+ref.Revision+".tar.gz")
	if info, err := os.Lstat(archivePath); err == nil {
		if !info.Mode().IsRegular() {
			return "", errors.New("cached upstream archive is not a regular file")
		}
		if verifyArchive(archivePath, ref.ArchiveSHA256) == nil {
			return archivePath, nil
		}
		if err := os.Remove(archivePath); err != nil {
			return "", err
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ref.Archive, nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("upstream archive download: %s", resp.Status)
	}
	tmp, err := os.CreateTemp(cache, ".mac2jb-")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	hash := sha256.New()
	copyBuffer := make([]byte, 64<<10)
	_, copyErr := io.CopyBuffer(io.MultiWriter(tmp, hash), resp.Body, copyBuffer)
	closeErr := tmp.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return "", err
	}
	if hex.EncodeToString(hash.Sum(nil)) != ref.ArchiveSHA256 {
		return "", errors.New("upstream archive SHA-256 mismatch")
	}
	if err := os.Rename(tmp.Name(), archivePath); err != nil {
		return "", err
	}
	return archivePath, nil
}

// ExtractReferenceFiles unpacks regular files selected by allow (or all regular
// files when allow is nil) from a verified mac2jb archive into dest.
func ExtractReferenceFiles(archivePath, revision, dest string, allow func(string) bool) error {
	return extractTarGz(archivePath, revision, dest, allow, true)
}

type tarCopyWriter struct{ file *os.File }

func (w tarCopyWriter) Write(p []byte) (int, error) { return w.file.Write(p) }

type tarDiscardWriter struct{}

func (tarDiscardWriter) Write(p []byte) (int, error) { return len(p), nil }

type tarEntryReader struct {
	reader    io.Reader
	remaining int64
}

func (r *tarEntryReader) Read(p []byte) (int, error) {
	if r.remaining == 0 {
		return 0, io.EOF
	}
	if int64(len(p)) > r.remaining {
		p = p[:int(r.remaining)]
	}
	n, err := r.reader.Read(p)
	r.remaining -= int64(n)
	return n, err
}

func copyTarEntry(dst io.Writer, r *tarEntryReader, buf []byte) error {
	_, err := io.CopyBuffer(dst, r, buf)
	if err != nil {
		return err
	}
	if r.remaining != 0 {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func discardTarPadding(r io.Reader, size int64, buf []byte) error {
	padding := (512 - size%512) % 512
	for padding > 0 {
		n := int64(len(buf))
		if padding < n {
			n = padding
		}
		read, err := r.Read(buf[:int(n)])
		padding -= int64(read)
		if err != nil && err != io.EOF {
			return err
		}
		if padding == 0 {
			return nil
		}
		if err == io.EOF || read == 0 {
			return io.ErrUnexpectedEOF
		}
	}
	return nil
}

func readTarMetadata(r io.Reader, size int64, buf []byte) ([]byte, error) {
	if size < 0 || int64(int(size)) != size {
		return nil, tar.ErrHeader
	}
	if size > 1<<20 {
		return nil, tar.ErrFieldTooLong
	}
	data := make([]byte, int(size))
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, err
	}
	if err := discardTarPadding(r, size, buf); err != nil {
		return nil, err
	}
	return data, nil
}

func tarZeroBlock(block []byte) bool {
	for _, c := range block {
		if c != 0 {
			return false
		}
	}
	return true
}

func nextTarBlock(r io.Reader, block *[512]byte) error {
	if _, err := io.ReadFull(r, block[:]); err != nil {
		return err
	}
	if !tarZeroBlock(block[:]) {
		return nil
	}
	if _, err := io.ReadFull(r, block[:]); err != nil {
		if err == io.EOF {
			return io.EOF
		}
		return err
	}
	if tarZeroBlock(block[:]) {
		return io.EOF
	}
	return tar.ErrHeader
}

func parseTarNumeric(b []byte) (int64, bool) {
	if len(b) > 0 && b[0]&0x80 != 0 {
		var inv byte
		if b[0]&0x40 != 0 {
			inv = 0xff
		}
		var x uint64
		for i, c := range b {
			c ^= inv
			if i == 0 {
				c &= 0x7f
			}
			if x>>56 != 0 {
				return 0, false
			}
			x = x<<8 | uint64(c)
		}
		if x>>63 != 0 {
			return 0, false
		}
		if inv == 0xff {
			return ^int64(x), true
		}
		return int64(x), true
	}
	start, end := 0, len(b)
	for start < end && (b[start] == ' ' || b[start] == 0) {
		start++
	}
	for end > start && (b[end-1] == ' ' || b[end-1] == 0) {
		end--
	}
	if start == end {
		return 0, true
	}
	if b[start] == '+' {
		start++
		if start == end {
			return 0, false
		}
	}
	var x uint64
	for _, c := range b[start:end] {
		if c < '0' || c > '7' {
			return 0, false
		}
		digit := uint64(c - '0')
		if x > (^uint64(0)-digit)/8 {
			return 0, false
		}
		x = x*8 + digit
	}
	return int64(x), true
}

func validTarChecksum(block []byte) bool {
	want, ok := parseTarNumeric(block[148:156])
	if !ok {
		return false
	}
	var unsigned, signed int64
	for i, c := range block {
		if 148 <= i && i < 156 {
			c = ' '
		}
		unsigned += int64(c)
		signed += int64(int8(c))
	}
	return want == unsigned || want == signed
}

func tarCString(b []byte) []byte {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		return b[:i]
	}
	return b
}

func tarMagic(block []byte, magic string) bool {
	for i := 0; i < len(magic); i++ {
		if block[257+i] != magic[i] {
			return false
		}
	}
	return true
}

func tarHeaderName(block []byte) string {
	name := tarCString(block[0:100])
	if !tarMagic(block, "ustar\x00") {
		return string(name)
	}
	prefix := tarCString(block[345:500])
	if len(prefix) == 0 {
		return string(name)
	}
	var joined strings.Builder
	joined.Grow(len(prefix) + 1 + len(name))
	joined.Write(prefix)
	joined.WriteByte('/')
	joined.Write(name)
	return joined.String()
}

func parseTarHeader(block []byte) (string, int64, byte, error) {
	if !validTarChecksum(block) {
		return "", 0, 0, tar.ErrHeader
	}
	for _, field := range [...][]byte{block[100:108], block[108:116], block[116:124], block[136:148]} {
		if _, ok := parseTarNumeric(field); !ok {
			return "", 0, 0, tar.ErrHeader
		}
	}
	if tarMagic(block, "ustar\x00") || tarMagic(block, "ustar  \x00") {
		for _, field := range [...][]byte{block[329:337], block[337:345]} {
			if _, ok := parseTarNumeric(field); !ok {
				return "", 0, 0, tar.ErrHeader
			}
		}
	}
	size, ok := parseTarNumeric(block[124:136])
	if !ok {
		return "", 0, 0, tar.ErrHeader
	}
	return tarHeaderName(block), size, block[156], nil
}

func tarHeaderOnly(typeflag byte) bool {
	switch typeflag {
	case tar.TypeLink, tar.TypeSymlink, tar.TypeChar, tar.TypeBlock, tar.TypeDir, tar.TypeFifo:
		return true
	default:
		return false
	}
}

type tarPAXOverride struct {
	path    string
	size    int64
	hasPath bool
	hasSize bool
	sparse  bool
}

func parseTarPAX(data []byte) (tarPAXOverride, error) {
	var out tarPAXOverride
	for pos := 0; pos < len(data); {
		start := pos
		length := 0
		for pos < len(data) && data[pos] >= '0' && data[pos] <= '9' {
			digit := int(data[pos] - '0')
			if length > (len(data)-digit)/10 {
				return out, tar.ErrHeader
			}
			length = length*10 + digit
			pos++
		}
		if pos == start || pos >= len(data) || data[pos] != ' ' {
			return out, tar.ErrHeader
		}
		pos++
		end := start + length
		if end <= pos || end > len(data) || data[end-1] != '\n' {
			return out, tar.ErrHeader
		}
		record := data[pos : end-1]
		equals := bytes.IndexByte(record, '=')
		if equals <= 0 {
			return out, tar.ErrHeader
		}
		key := string(record[:equals])
		value := record[equals+1:]
		if bytes.IndexByte(record[:equals], 0) >= 0 ||
			((key == "path" || key == "linkpath" || key == "uname" || key == "gname") && bytes.IndexByte(value, 0) >= 0) {
			return out, tar.ErrHeader
		}
		switch key {
		case "path":
			out.path = string(value)
			out.hasPath = true
		case "size":
			if len(value) == 0 {
				return out, tar.ErrHeader
			}
			size, err := strconv.ParseInt(string(value), 10, 64)
			if err != nil {
				return out, tar.ErrHeader
			}
			out.size = size
			out.hasSize = true
		default:
			if len(value) != 0 && strings.HasPrefix(key, "GNU.sparse.") {
				out.sparse = true
			}
		}
		pos = end
	}
	return out, nil
}

func tarMetadataString(data []byte) string {
	if i := bytes.IndexByte(data, 0); i >= 0 {
		data = data[:i]
	}
	return string(data)
}

const tarTypeRegA = '\x00'

func extractTarGz(archivePath, revision, dest string, allow func(string) bool, rejectLinks bool) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	prefix := "mac2jb-" + revision + "/"
	dest = filepath.Clean(dest)
	destPrefix := dest + string(os.PathSeparator)
	if strings.HasSuffix(dest, string(os.PathSeparator)) {
		destPrefix = dest
	}
	createdDirs := make(map[string]struct{})
	seen := make(map[string]bool)
	copyBuffer := make([]byte, 64<<10)
	entryReader := &tarEntryReader{reader: gz}
	var block [512]byte
	var pax tarPAXOverride
	var gnuLongName string
	for {
		err := nextTarBlock(gz, &block)
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		name, size, typeflag, err := parseTarHeader(block[:])
		if err != nil {
			return err
		}
		switch typeflag {
		case tar.TypeXHeader, tar.TypeXGlobalHeader:
			data, err := readTarMetadata(gz, size, copyBuffer)
			if err != nil {
				return err
			}
			next, err := parseTarPAX(data)
			if err != nil {
				return err
			}
			if typeflag == tar.TypeXHeader {
				pax = next
			}
			continue
		case tar.TypeGNULongName, tar.TypeGNULongLink:
			data, err := readTarMetadata(gz, size, copyBuffer)
			if err != nil {
				return err
			}
			if typeflag == tar.TypeGNULongName {
				gnuLongName = tarMetadataString(data)
			}
			continue
		}
		if pax.hasPath {
			name = pax.path
		}
		if gnuLongName != "" {
			name = gnuLongName
		}
		if pax.hasSize {
			size = pax.size
		}
		sparse := pax.sparse || typeflag == tar.TypeGNUSparse
		pax = tarPAXOverride{}
		gnuLongName = ""
		if sparse {
			return errors.New("unsupported sparse archive entry")
		}
		if typeflag == tarTypeRegA && strings.HasSuffix(name, "/") {
			typeflag = tar.TypeDir
		}
		if !tarHeaderOnly(typeflag) && size < 0 {
			return tar.ErrHeader
		}
		switch typeflag {
		case tar.TypeDir:
			continue
		case tar.TypeSymlink, tar.TypeLink:
			rel, ok := strings.CutPrefix(name, prefix)
			if rejectLinks && ok && (allow == nil || allow(rel)) {
				return fmt.Errorf("archive contains link at requested path %q", rel)
			}
			continue
		case tar.TypeReg, tarTypeRegA:
		default:
			entryReader.remaining = size
			if err := copyTarEntry(tarDiscardWriter{}, entryReader, copyBuffer); err != nil {
				return err
			}
			if err := discardTarPadding(gz, size, copyBuffer); err != nil {
				return err
			}
			continue
		}
		rel, ok := strings.CutPrefix(name, prefix)
		if !ok || !fs.ValidPath(rel) || strings.Contains(rel, `\`) {
			return fmt.Errorf("invalid archive entry %q", name)
		}
		entryReader.remaining = size
		if allow != nil && !allow(rel) {
			if err := copyTarEntry(tarDiscardWriter{}, entryReader, copyBuffer); err != nil {
				return err
			}
			if err := discardTarPadding(gz, size, copyBuffer); err != nil {
				return err
			}
			continue
		}
		if seen[rel] {
			return fmt.Errorf("duplicate archive entry %q", rel)
		}
		seen[rel] = true
		target := destPrefix + filepath.FromSlash(rel)
		if runtime.GOOS == "windows" {
			target = filepath.Join(dest, filepath.FromSlash(rel))
		}
		dir := filepath.Dir(target)
		if _, ok := createdDirs[dir]; !ok {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return err
			}
			createdDirs[dir] = struct{}{}
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		copyErr := copyTarEntry(tarCopyWriter{out}, entryReader, copyBuffer)
		if err := errors.Join(copyErr, out.Close()); err != nil {
			return err
		}
		if err := discardTarPadding(gz, size, copyBuffer); err != nil {
			return err
		}
	}
	return nil
}

func ensureExtractedReference(ctx context.Context, cache string, m *manifest.Manifest) (string, error) {
	ref, err := m.ReferenceInfo()
	if err != nil {
		return "", err
	}
	archivePath, err := FetchReferenceArchive(ctx, cache, m)
	if err != nil {
		return "", err
	}
	extracted := filepath.Join(cache, "mac2jb-"+ref.Revision)
	marker := filepath.Join(extracted, ".verified-"+ref.ArchiveSHA256)
	if info, err := os.Lstat(marker); err == nil && info.Mode().IsRegular() {
		return extracted, nil
	}
	if err := os.RemoveAll(extracted); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(cache, ".mac2jb-extract-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	if err := extractTarGz(archivePath, ref.Revision, tmp, nil, false); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(tmp, filepath.Base(marker)), []byte(ref.Revision+"\n"), 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, extracted); err != nil {
		return "", err
	}
	return extracted, nil
}

func writeAssetFile(target string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".asset-")
	if err != nil {
		return err
	}
	err = tmp.Chmod(mode)
	if err == nil {
		_, err = tmp.Write(data)
	}
	err = errors.Join(err, tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), target)
	}
	os.Remove(tmp.Name())
	return err
}

// PrepareRuntime fetches and verifies all pinned Node runtimes, bundled host
// profiles, session tools, launcher saves, notices, and platform USB sidecars.
func PrepareRuntime(ctx context.Context, cache, assets, platform string, m *manifest.Manifest) error {
	if platform != "" {
		if err := PrepareNodeForPlatform(cache, assets, platform, m); err != nil {
			return err
		}
	} else {
		if err := PrepareNode(cache, assets, m); err != nil {
			return err
		}
	}
	needUpstream := false
	for _, p := range m.Profiles {
		if p.Distribution.Available() {
			needUpstream = true
			break
		}
	}
	if !needUpstream {
		for _, c := range m.Components {
			if c.Distribution.Available() && c.Upstream != "any2jb" &&
				c.Upstream != "https://github.com/egoist/mygo" && c.Upstream != "https://nodejs.org" {
				needUpstream = true
				break
			}
		}
	}
	if !needUpstream {
		return nil
	}
	extracted, err := ensureExtractedReference(ctx, cache, m)
	if err != nil {
		return err
	}
	absCache, err := filepath.Abs(cache)
	if err != nil {
		return err
	}
	absExtracted, err := filepath.Abs(extracted)
	if err != nil {
		return err
	}
	sourceRoot, err := os.OpenRoot(absExtracted)
	if err != nil {
		return err
	}
	defer sourceRoot.Close()

	copyVerified := func(rel string, mode os.FileMode) error {
		data, err := sourceRoot.ReadFile(rel)
		if err != nil {
			return err
		}
		return writeAssetFile(filepath.Join(assets, filepath.FromSlash(rel)), data, mode)
	}

	for _, p := range m.Profiles {
		if !p.Distribution.Available() {
			continue
		}
		files, err := m.ProfileFiles(absExtracted, p.ID)
		if err != nil {
			return err
		}
		for _, f := range files {
			if err := copyVerified(f, 0o644); err != nil {
				return err
			}
		}
	}

	needDarwinHelpers := false
	for _, c := range m.Components {
		if !c.Distribution.Available() {
			continue
		}
		if c.Upstream == "any2jb" || c.Upstream == "https://github.com/egoist/mygo" || c.Upstream == "https://nodejs.org" {
			continue
		}
		if platform != "" && c.ResourcePlatform != "" && c.ResourcePlatform != platform {
			continue
		}
		if c.Source != nil {
			files, err := m.ToolSourceFiles(absExtracted, c.ID)
			if err != nil {
				return err
			}
			for _, f := range files {
				if err := copyVerified(f, 0o644); err != nil {
					return err
				}
			}
			continue
		}
		if c.ID == "libusbd-dylib" || slices.Contains(m.Runtime.Helpers, c.ID) {
			needDarwinHelpers = true
			continue
		}
		data, err := m.ReadAt(absExtracted, c.ID, c.Path)
		if err != nil {
			return err
		}
		if c.PackagedGzip != "" {
			var buf bytes.Buffer
			gz, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
			if err != nil {
				return err
			}
			if _, err := gz.Write(data); err != nil {
				return err
			}
			if err := gz.Close(); err != nil {
				return err
			}
			_ = os.Remove(filepath.Join(assets, c.ResourcePlatform, filepath.FromSlash(c.Path)))
			target := filepath.Join(assets, c.ResourcePlatform, filepath.FromSlash(c.PackagedGzip))
			if err := writeAssetFile(target, buf.Bytes(), 0o644); err != nil {
				return err
			}
			continue
		}
		mode := os.FileMode(0o644)
		if c.ID == "driver-installer" || c.ID == "usbgadget-binary" {
			mode = 0o755
		}
		target := filepath.Join(assets, c.ResourcePlatform, filepath.FromSlash(c.Path))
		if err := writeAssetFile(target, data, mode); err != nil {
			return err
		}
	}

	if !needDarwinHelpers {
		return nil
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return errors.New("building darwin-arm64 USB helpers requires Apple Silicon macOS (pass -platform linux-amd64 or linux-arm64 on Linux)")
	}
	stage, err := os.MkdirTemp(absCache, ".native-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := nativehelper.Build(ctx, io.Discard, absExtracted, stage, m); err != nil {
		return err
	}
	absAssets, err := filepath.Abs(assets)
	if err != nil {
		return err
	}
	compiledDigests := make(map[string]string, 5)
	for _, item := range []struct {
		id, stageRel string
	}{
		{"libusbd-dylib", "vendor/libusbd/libusbd.dylib"},
		{"sender", "sender"},
		{"commands", "commands"},
		{"keyboard", "keyboard"},
		{"civswitch-hid", "civswitch-hid"},
	} {
		var comp manifest.Component
		found := false
		for _, candidate := range m.Components {
			if candidate.ID == item.id {
				comp = candidate
				found = true
				break
			}
		}
		if !found || !comp.Distribution.Available() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(stage, filepath.FromSlash(item.stageRel)))
		if err != nil {
			return err
		}
		if err := manifest.VerifyBinaryArchitecture("darwin-arm64", data); err != nil {
			return fmt.Errorf("%s: %w", comp.ID, err)
		}
		sum := sha256.Sum256(data)
		compiledDigests[comp.ID] = hex.EncodeToString(sum[:])
		target := filepath.Join(assets, comp.ResourcePlatform, filepath.FromSlash(comp.Path))
		if err := writeAssetFile(target, data, 0o755); err != nil {
			return err
		}
	}
	if len(compiledDigests) > 0 {
		if err := m.ApplyCompiledDarwinDigests(compiledDigests); err != nil {
			return err
		}
		manifestDir := filepath.Join(filepath.Dir(absAssets), "internal", "manifest")
		if info, err := os.Stat(filepath.Join(manifestDir, "profiles.json")); err == nil && info.Mode().IsRegular() {
			if err := manifest.WriteCompiledDarwinDigests(filepath.Join(manifestDir, "profiles.json.built"), compiledDigests); err != nil {
				return err
			}
		}
	}
	return nil
}
