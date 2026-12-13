package plugins

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func BenchmarkVerifyDirectoryTree(b *testing.B) {
	dir := filepath.Join(b.TempDir(), "tree")
	payload := bytes.Repeat([]byte("0123456789abcdef"), 128)
	for i := range 96 {
		path := filepath.Join(dir, fmt.Sprintf("group%02d", i%8), fmt.Sprintf("file%03d.bin", i))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(path, payload, 0o400); err != nil {
			b.Fatal(err)
		}
	}
	want := benchmarkTreeDigest(b, dir)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := verifyDirectoryTree(dir, 96, want); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkExtractZipTree(b *testing.B) {
	archivePath := filepath.Join(b.TempDir(), "tree.zip")
	archive, err := os.Create(archivePath)
	if err != nil {
		b.Fatal(err)
	}
	zw := zip.NewWriter(archive)
	payload := bytes.Repeat([]byte("0123456789abcdef"), 256)
	for i := range 128 {
		w, err := zw.Create(fmt.Sprintf("repo/group%02d/file%03d.bin", i%8, i))
		if err != nil {
			b.Fatal(err)
		}
		if _, err := w.Write(payload); err != nil {
			b.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		b.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		b.Fatal(err)
	}
	base := b.TempDir()
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		dest := filepath.Join(base, "out-"+strconv.Itoa(i))
		if err := extractZipTree(archivePath, "repo/", dest, nil); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkVerifyFileDigest(b *testing.B) {
	payload := bytes.Repeat([]byte("0123456789abcdef"), 256*1024)
	path := filepath.Join(b.TempDir(), "payload.bin")
	if err := os.WriteFile(path, payload, 0o400); err != nil {
		b.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	want := hex.EncodeToString(sum[:])
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := verifyFileDigest(path, want); err != nil {
			b.Fatal(err)
		}
	}
}

func benchmarkTreeDigest(b *testing.B, dir string) string {
	b.Helper()
	type item struct{ name, digest string }
	var items []item
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		items = append(items, item{name: filepath.ToSlash(rel), digest: hex.EncodeToString(sum[:])})
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
	slices.SortFunc(items, func(a, b item) int { return strings.Compare(a.name, b.name) })
	tree := sha256.New()
	for _, it := range items {
		_, _ = tree.Write([]byte(it.name))
		_, _ = tree.Write([]byte{0})
		_, _ = tree.Write([]byte(it.digest))
		_, _ = tree.Write([]byte{'\n'})
	}
	return hex.EncodeToString(tree.Sum(nil))
}
