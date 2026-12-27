package civswitch

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thedavidweng/any2jb/internal/session"
)

func benchmarkBackupLines(b *testing.B, payload []byte) []string {
	b.Helper()
	lines := make([]string, 0, len(payload)/512+3)
	add := func(kind string, frame backupFrame) {
		data, err := json.Marshal(frame)
		if err != nil {
			b.Fatal(err)
		}
		lines = append(lines, backupFramePrefix+kind+" "+string(data))
	}
	add("BEGIN", backupFrame{Version: 1, Directory: singleSaveDirectory, Count: 1, ChunkSize: 512})
	name := hex.EncodeToString([]byte("XSTRIG.Civ7Save"))
	add("FILE", backupFrame{NameHex: name, Size: len(payload)})
	for offset := 0; offset < len(payload); offset += 512 {
		end := min(offset+512, len(payload))
		add("CHUNK", backupFrame{Offset: offset, Hex: hex.EncodeToString(payload[offset:end])})
	}
	sum := fnv.New32a()
	_, _ = sum.Write(payload)
	add("FILE_END", backupFrame{Size: len(payload), FNV32: fmt.Sprintf("%08x", sum.Sum32())})
	add("END", backupFrame{Count: 1})
	return lines
}

func BenchmarkBackupReceiverStreamAndCommit(b *testing.B) {
	payload := make([]byte, 2<<20)
	for i := range payload {
		payload[i] = byte(i*31 + i>>8)
	}
	lines := benchmarkBackupLines(b, payload)
	backups := b.TempDir()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		receiver := &backupReceiver{
			backups: backups,
			address: "192.0.2.2",
			report:  func(session.Progress) {},
		}
		for _, line := range lines {
			if err := receiver.accept(line); err != nil {
				b.Fatal(err)
			}
		}
		final, err := receiver.commit()
		receiver.discard()
		if err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
		if err := os.RemoveAll(final); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
	}
}

func BenchmarkBuildStageHex(b *testing.B) {
	var core bytes.Buffer
	for core.Len() < 256<<10 {
		core.WriteString("await log('line with unicode 测试 and CRLF');\r\n")
	}
	coreJS := core.Bytes()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		stageHex, asciiWrapped, err := buildStageHex(coreJS)
		if err != nil {
			b.Fatal(err)
		}
		if len(stageHex) == 0 || len(asciiWrapped) == 0 {
			b.Fatal("empty stage output")
		}
	}
}

func BenchmarkDecodeHomebrewEvents(b *testing.B) {
	var stream bytes.Buffer
	message := strings.Repeat("x", 64<<10)
	for i := 0; i < 16; i++ {
		event, err := json.Marshal(map[string]string{"type": "status", "message": message})
		if err != nil {
			b.Fatal(err)
		}
		stream.WriteString(homebrewPrefix)
		stream.Write(event)
		stream.WriteByte('\n')
	}
	stream.WriteString(homebrewPrefix + `{"type":"result","result":{"ok":true}}` + "\n")
	input := stream.Bytes()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result, err := decodeHomebrewEvents(bytes.NewReader(input), nil)
		if err != nil {
			b.Fatal(err)
		}
		if len(result) == 0 {
			b.Fatal("missing result")
		}
	}
}

func BenchmarkCopyTree(b *testing.B) {
	base := b.TempDir()
	source := filepath.Join(base, "source")
	targets := filepath.Join(base, "targets")
	if err := os.Mkdir(targets, 0o700); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 32; i++ {
		dir := filepath.Join(source, fmt.Sprintf("dir%d", i%4))
		if err := os.MkdirAll(dir, 0o700); err != nil {
			b.Fatal(err)
		}
		data := make([]byte, 256<<10)
		for j := range data {
			data[j] = byte(i + j*17)
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("file%d.bin", i)), data, 0o600); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		target := filepath.Join(targets, fmt.Sprintf("copy-%d", i))
		if err := copyTree(source, target); err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
		if err := os.RemoveAll(target); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
	}
}
