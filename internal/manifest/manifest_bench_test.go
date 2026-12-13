package manifest_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thedavidweng/any2jb/internal/manifest"
)

func writeBenchFile(b *testing.B, root, name string, data []byte, perm os.FileMode) {
	b.Helper()
	target := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(target, data, perm); err != nil {
		b.Fatal(err)
	}
}

func benchDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func BenchmarkLoad(b *testing.B) {
	for b.Loop() {
		m, err := manifest.Load()
		if err != nil {
			b.Fatal(err)
		}
		if len(m.Components) == 0 {
			b.Fatal("empty manifest")
		}
	}
}

func BenchmarkVerifyComponent(b *testing.B) {
	root := b.TempDir()
	data := make([]byte, 4<<20)
	for i := range data {
		data[i] = byte(i * 31)
	}
	writeBenchFile(b, root, "payload.bin", data, 0o600)
	m := &manifest.Manifest{Components: []manifest.Component{{
		ID: "payload", Path: "payload.bin", SHA256: benchDigest(data),
	}}}
	b.ResetTimer()
	for b.Loop() {
		if err := m.Verify(root, "payload"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkToolSourceFiles(b *testing.B) {
	root := b.TempDir()
	files := map[string][]byte{}
	var lines []string
	for i := range 64 {
		name := fmt.Sprintf("tree/mod%d.cjs", i)
		body := []byte(strings.Repeat("// module\n", 64))
		files[name] = body
		writeBenchFile(b, root, name, body, 0o600)
		lines = append(lines, benchDigest(body)+"  "+name)
	}
	inventory := []byte(strings.Join(lines, "\n") + "\n")
	writeBenchFile(b, root, "INVENTORY", inventory, 0o600)
	m := &manifest.Manifest{Components: []manifest.Component{{
		ID: "bench-tool", Path: "INVENTORY", SHA256: benchDigest(inventory),
		Source: &manifest.ToolSource{
			Directory: ".", Format: "sha256sums", Files: len(files),
		},
	}}}
	b.ResetTimer()
	for b.Loop() {
		if _, err := m.ToolSourceFiles(root, "bench-tool"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCheckPackage(b *testing.B) {
	root := b.TempDir()
	var components []manifest.Component
	for i := range 24 {
		data := make([]byte, 128<<10)
		for j := range data {
			data[j] = byte(i + j)
		}
		name := fmt.Sprintf("res/asset%d.bin", i)
		writeBenchFile(b, root, name, data, 0o600)
		components = append(components, manifest.Component{
			ID: fmt.Sprintf("asset%d", i), Path: name, SHA256: benchDigest(data),
			Distribution: manifest.Distribution{Decision: "may-ship", Bundled: true, Notice: "fixture NOTICE"},
		})
	}
	m := &manifest.Manifest{Components: components}
	b.ResetTimer()
	for b.Loop() {
		if err := m.CheckPackage(root); err != nil {
			b.Fatal(err)
		}
	}
}
