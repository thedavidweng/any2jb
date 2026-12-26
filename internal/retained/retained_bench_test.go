package retained

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thedavidweng/any2jb/internal/manifest"
)

func benchmarkPayload(size int, seed byte) []byte {
	data := make([]byte, size)
	for i := range data {
		data[i] = seed + byte(i%251)
	}
	return data
}

func writeBenchmarkFile(tb testing.TB, root, name string, data []byte) {
	tb.Helper()
	target := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(target, data, 0o600); err != nil {
		tb.Fatal(err)
	}
}

func BenchmarkVerifyHomebrewRuntime(b *testing.B) {
	dir := b.TempDir()
	payload := benchmarkPayload(16<<10, 1)
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])
	type fileEntry struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	}
	entries := make([]fileEntry, 0, 128)
	for i := range 128 {
		name := fmt.Sprintf("group%02d/file%03d.bin", i/16, i)
		writeBenchmarkFile(b, dir, name, payload)
		entries = append(entries, fileEntry{Path: name, SHA256: digest})
	}
	document, err := json.Marshal(map[string]any{
		"lockSha256": "benchmark-lock", "fontAdapterSha256": "benchmark-adapter", "files": entries,
	})
	if err != nil {
		b.Fatal(err)
	}
	writeBenchmarkFile(b, dir, "manifest.json", document)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := VerifyHomebrewRuntime(dir, "benchmark-lock", "benchmark-adapter"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkStageTools(b *testing.B) {
	source := b.TempDir()
	payload := benchmarkPayload(16<<10, 2)
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])
	var inventory strings.Builder
	for i := range 64 {
		name := fmt.Sprintf("dir%02d/file%02d.cjs", i/8, i%8)
		writeBenchmarkFile(b, source, "vendor/tool/"+name, payload)
		fmt.Fprintf(&inventory, "%s  %s\n", digest, name)
	}
	inventoryData := []byte(inventory.String())
	writeBenchmarkFile(b, source, "packaging/tool-SHA256SUMS", inventoryData)
	inventorySum := sha256.Sum256(inventoryData)
	m := &manifest.Manifest{Components: []manifest.Component{{
		ID: "bench-tool", Path: "packaging/tool-SHA256SUMS", SHA256: hex.EncodeToString(inventorySum[:]),
		Source:       &manifest.ToolSource{Directory: "vendor/tool", Format: "sha256sums", Files: 64},
		Distribution: manifest.Distribution{Decision: "blocked", Reason: "benchmark fixture"},
	}}}
	support := b.TempDir()
	options := StageOptions{
		Support: support, Version: "0.1.0", SourceRoot: source,
		Manifest: m, Components: []string{"bench-tool"},
	}
	dest := filepath.Join(support, "tools", "0.1.0", "tools", "bench-tool")
	if err := os.RemoveAll(dest); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		root, staged, err := StageTools(options)
		if err != nil || len(staged) != 1 || root == "" {
			b.Fatalf("staging failed: root=%q staged=%v err=%v", root, staged, err)
		}
		b.StopTimer()
		if err := os.RemoveAll(dest); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
	}
}

func BenchmarkValidateModsFolder(b *testing.B) {
	root := b.TempDir()
	for i := range 500 {
		writeBenchmarkFile(b, root, fmt.Sprintf("contents/0100000000010000/romfs/dir%02d/file%03d.bin", i/50, i), []byte("x"))
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := validateModsFolder(root); err != nil {
			b.Fatal(err)
		}
	}
}
