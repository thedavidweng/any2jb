package engine_test

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thedavidweng/any2jb/internal/engine"
	"github.com/thedavidweng/any2jb/internal/manifest"
)

type referenceArchiveEntry struct {
	header tar.Header
	data   string
}

func writeReferenceTestArchive(t testing.TB, path string, entries []referenceArchiveEntry) {
	t.Helper()
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	for _, entry := range entries {
		header := entry.header
		if err := tw.WriteHeader(&header); err != nil {
			t.Fatal(err)
		}
		if len(entry.data) != 0 {
			if _, err := tw.Write([]byte(entry.data)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestExtractReferenceFilesTarFormats(t *testing.T) {
	root := t.TempDir()
	revision := "testrev"
	prefix := "mac2jb-" + revision + "/"
	ustarName := prefix + strings.Repeat("u", 70) + "/" + strings.Repeat("v", 40) + ".txt"
	paxName := prefix + strings.Repeat("p", 110) + ".txt"
	gnuName := prefix + strings.Repeat("g", 110) + ".txt"
	entries := []referenceArchiveEntry{
		{header: tar.Header{Name: prefix + "short.txt", Mode: 0o600, Size: 5, Format: tar.FormatUSTAR}, data: "short"},
		{header: tar.Header{Name: ustarName, Mode: 0o600, Size: 5, Format: tar.FormatUSTAR}, data: "ustar"},
		{header: tar.Header{Name: paxName, Mode: 0o600, Size: 3, Format: tar.FormatPAX}, data: "pax"},
		{header: tar.Header{Name: gnuName, Mode: 0o600, Size: 3, Format: tar.FormatGNU}, data: "gnu"},
	}
	archive := filepath.Join(root, "reference.tar.gz")
	writeReferenceTestArchive(t, archive, entries)
	dest := filepath.Join(root, "extract")
	if err := engine.ExtractReferenceFiles(archive, revision, dest, nil); err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		got, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(strings.TrimPrefix(entry.header.Name, prefix))))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != entry.data {
			t.Fatalf("%s = %q, want %q", entry.header.Name, got, entry.data)
		}
	}
}

func TestExtractReferenceFilesSkipsUnrequestedEntries(t *testing.T) {
	root := t.TempDir()
	revision := "testrev"
	prefix := "mac2jb-" + revision + "/"
	unwanted := strings.Repeat("x", 1025)
	entries := []referenceArchiveEntry{
		{header: tar.Header{Name: prefix + "unwanted.bin", Mode: 0o600, Size: int64(len(unwanted))}, data: unwanted},
		{header: tar.Header{Name: prefix + "wanted.txt", Mode: 0o600, Size: 6}, data: "wanted"},
	}
	archive := filepath.Join(root, "reference.tar.gz")
	writeReferenceTestArchive(t, archive, entries)
	dest := filepath.Join(root, "extract")
	if err := engine.ExtractReferenceFiles(archive, revision, dest, func(rel string) bool { return rel == "wanted.txt" }); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "wanted.txt"))
	if err != nil || string(got) != "wanted" {
		t.Fatalf("wanted.txt = %q, %v", got, err)
	}
	if _, err := os.Lstat(filepath.Join(dest, "unwanted.bin")); !os.IsNotExist(err) {
		t.Fatal("unrequested file extracted")
	}
}

func TestExtractReferenceFilesRejectsDuplicatesAndLinks(t *testing.T) {
	root := t.TempDir()
	revision := "testrev"
	prefix := "mac2jb-" + revision + "/"
	duplicate := []referenceArchiveEntry{
		{header: tar.Header{Name: prefix + "same.txt", Mode: 0o600, Size: 1}, data: "a"},
		{header: tar.Header{Name: prefix + "same.txt", Mode: 0o600, Size: 1}, data: "b"},
	}
	archive := filepath.Join(root, "duplicate.tar.gz")
	writeReferenceTestArchive(t, archive, duplicate)
	if err := engine.ExtractReferenceFiles(archive, revision, filepath.Join(root, "duplicate"), nil); err == nil || !strings.Contains(err.Error(), "duplicate archive entry") {
		t.Fatalf("duplicate error = %v", err)
	}

	linked := []referenceArchiveEntry{
		{header: tar.Header{Name: prefix + "link", Typeflag: tar.TypeSymlink, Linkname: "target"}},
	}
	archive = filepath.Join(root, "linked.tar.gz")
	writeReferenceTestArchive(t, archive, linked)
	if err := engine.ExtractReferenceFiles(archive, revision, filepath.Join(root, "linked"), nil); err == nil || !strings.Contains(err.Error(), "link at requested path") {
		t.Fatalf("link error = %v", err)
	}
	if err := engine.ExtractReferenceFiles(archive, revision, filepath.Join(root, "unrequested-link"), func(string) bool { return false }); err != nil {
		t.Fatal(err)
	}
}

func TestExtractReferenceFilesRejectsForeignEntries(t *testing.T) {
	root := t.TempDir()
	revision := "testrev"
	entries := []referenceArchiveEntry{
		{header: tar.Header{Name: "other/file.txt", Mode: 0o600, Size: 1}, data: "x"},
	}
	archive := filepath.Join(root, "reference.tar.gz")
	writeReferenceTestArchive(t, archive, entries)
	if err := engine.ExtractReferenceFiles(archive, revision, filepath.Join(root, "extract"), nil); err == nil || !strings.Contains(err.Error(), "invalid archive entry") {
		t.Fatalf("foreign entry error = %v", err)
	}
}

func benchmarkPayload(seed uint32, size int) []byte {
	data := make([]byte, size)
	x := seed*2654435761 + 1
	for i := range data {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		data[i] = byte(x)
	}
	return data
}

func writeReferenceBenchmarkArchive(b *testing.B, path, revision string, files, fileSize int) {
	b.Helper()
	out, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	prefix := "mac2jb-" + revision + "/"
	for i := 0; i < files; i++ {
		data := benchmarkPayload(uint32(i+1), fileSize)
		name := fmt.Sprintf("%sdir%02d/file%03d.dat", prefix, i/8, i)
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(data))}); err != nil {
			b.Fatal(err)
		}
		if _, err := tw.Write(data); err != nil {
			b.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		b.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		b.Fatal(err)
	}
	if err := out.Close(); err != nil {
		b.Fatal(err)
	}
}

func benchmarkELF(size int) []byte {
	data := benchmarkPayload(7, size)
	for i := 0; i < 64; i++ {
		data[i] = 0
	}
	copy(data, []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(data[16:], 2)
	binary.LittleEndian.PutUint16(data[18:], 62)
	binary.LittleEndian.PutUint32(data[20:], 1)
	binary.LittleEndian.PutUint16(data[52:], 64)
	return data
}

func benchmarkStageOptions(b *testing.B, binarySize int) engine.Options {
	b.Helper()
	assets := b.TempDir()
	support := b.TempDir()
	b.Cleanup(func() { makeBenchmarkWritable(support) })
	node := benchmarkELF(binarySize)
	bridge := []byte("structured bridge fixture")
	m := &manifest.Manifest{Runtime: manifest.Runtime{
		Platform: "linux-amd64", NodeVersion: "24.22.1",
		Node: "node", Bridge: "bridge",
	}}
	for _, item := range []struct {
		id   string
		data []byte
	}{
		{"node", node},
		{"bridge", bridge},
	} {
		name := "runtime/" + item.id
		if err := os.MkdirAll(filepath.Dir(filepath.Join(assets, name)), 0o700); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(assets, name), item.data, 0o700); err != nil {
			b.Fatal(err)
		}
		digest := sha256.Sum256(item.data)
		m.Components = append(m.Components, manifest.Component{
			ID: item.id, Path: name, SHA256: hex.EncodeToString(digest[:]),
			Distribution: manifest.Distribution{Decision: "may-ship", Bundled: true},
		})
	}
	return engine.Options{Assets: assets, Support: support, Version: "0.1.0", Manifest: m}
}

func makeBenchmarkWritable(path string) {
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(p, 0o700)
		}
		return nil
	})
}

func BenchmarkExtractReferenceFiles(b *testing.B) {
	root := b.TempDir()
	revision := "testrev"
	archive := filepath.Join(root, "reference.tar.gz")
	writeReferenceBenchmarkArchive(b, archive, revision, 128, 8*1024)
	dest := filepath.Join(root, "extract")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := engine.ExtractReferenceFiles(archive, revision, dest, nil); err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
		if err := os.RemoveAll(dest); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
	}
}

func BenchmarkStageWarmVerify(b *testing.B) {
	o := benchmarkStageOptions(b, 1*1024*1024)
	if _, err := engine.Stage(o); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := engine.Stage(o); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkStageColdInstall(b *testing.B) {
	o := benchmarkStageOptions(b, 4*1024*1024)
	runtimeRoot := filepath.Join(o.Support, "runtime")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := engine.Stage(o); err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
		makeBenchmarkWritable(o.Support)
		if err := os.RemoveAll(runtimeRoot); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
	}
}
