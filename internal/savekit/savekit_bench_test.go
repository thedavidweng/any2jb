package savekit_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thedavidweng/any2jb/internal/savekit"
)

type savekitBenchCase struct {
	files int
	size  int
}

var savekitBenchCases = []savekitBenchCase{
	{files: 64, size: 16 << 10},
	{files: 16, size: 256 << 10},
}

func writeSavekitBenchTree(tb testing.TB, files, size int) string {
	tb.Helper()
	dir := tb.TempDir()
	payload := make([]byte, size)
	entries := make([]map[string]any, 0, files)
	for i := range files {
		for j := range payload {
			payload[j] = byte(j*31 + i)
		}
		sum := sha256.Sum256(payload)
		name := fmt.Sprintf("file%03d.bin", i)
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			tb.Fatal(err)
		}
		if err := os.WriteFile(full, payload, 0o600); err != nil {
			tb.Fatal(err)
		}
		entries = append(entries, map[string]any{
			"path": "/" + name, "size": size, "sha256": hex.EncodeToString(sum[:]),
		})
	}
	manifest := map[string]any{
		"programId": "010012900d38a000",
		"uid":       "11111111111111111111111111111111",
		"space":     1, "type": 1, "rank": 0, "index": 0,
		"files": files, "bytes": int64(files) * int64(size),
		"partial": false, "failed": []any{}, "entries": entries,
	}
	encoded, err := json.Marshal(manifest)
	if err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), encoded, 0o600); err != nil {
		tb.Fatal(err)
	}
	return dir
}

func TestSavekitLargeTreeOperations(t *testing.T) {
	dir := writeSavekitBenchTree(t, 16, 256<<10)
	if err := savekit.VerifyExport(dir); err != nil {
		t.Fatal(err)
	}
	export, err := savekit.ReadExport(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(export.Files) != 16 {
		t.Fatalf("read %d files", len(export.Files))
	}
	writePreview, err := savekit.PreviewWrite(dir)
	if err != nil {
		t.Fatal(err)
	}
	restorePreview, err := savekit.PreviewRestore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if writePreview.Digest != restorePreview.Digest || writePreview.Bytes != restorePreview.Bytes {
		t.Fatalf("write preview %+v, restore preview %+v", writePreview, restorePreview)
	}
}

func TestPreviewWriteDigestWithLongPaths(t *testing.T) {
	source, want := writeSource(t, map[string]string{
		strings.Repeat("a", 80) + ".bin": "long path\n",
	})
	preview, err := savekit.PreviewWrite(source)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Digest != want {
		t.Fatalf("preview digest %q, want %q", preview.Digest, want)
	}
}

func runSavekitBench(b *testing.B, run func(string) error) {
	b.Helper()
	for _, benchCase := range savekitBenchCases {
		b.Run(fmt.Sprintf("%d_files_%d_KiB", benchCase.files, benchCase.size>>10), func(b *testing.B) {
			dir := writeSavekitBenchTree(b, benchCase.files, benchCase.size)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if err := run(dir); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkVerifyExport(b *testing.B) {
	runSavekitBench(b, savekit.VerifyExport)
}

func BenchmarkReadExport(b *testing.B) {
	runSavekitBench(b, func(dir string) error {
		_, err := savekit.ReadExport(dir)
		return err
	})
}

func BenchmarkPreviewWrite(b *testing.B) {
	runSavekitBench(b, func(dir string) error {
		_, err := savekit.PreviewWrite(dir)
		return err
	})
}

func BenchmarkPreviewRestore(b *testing.B) {
	runSavekitBench(b, func(dir string) error {
		_, err := savekit.PreviewRestore(dir)
		return err
	})
}
