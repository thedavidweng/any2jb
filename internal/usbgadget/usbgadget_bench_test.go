package usbgadget

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var (
	benchmarkCivKeySink       uint32
	benchmarkPayloadSink      *CivSwitchPayload
	benchmarkMacroDoneSink    bool
	benchmarkMacroEventSink   int
	benchmarkKeyboardSentSink int
)

func benchmarkCivSwitchLines(lines, repetitions int) []string {
	row := strings.Repeat("abcABC123!@# aaZZ00--==", repetitions)
	out := make([]string, lines)
	for i := range out {
		out[i] = row
	}
	return out
}

func benchmarkCivSwitchPayloadFile(b *testing.B, lines, repetitions int) (string, int64) {
	b.Helper()
	rows := benchmarkCivSwitchLines(lines, repetitions)
	data := []byte(strings.Join(rows, "\n") + "\n")
	path := filepath.Join(b.TempDir(), "payload.txt")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		b.Fatal(err)
	}
	return path, int64(len(data))
}

func BenchmarkCivKeyForASCII(b *testing.B) {
	const input = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890 \t-=[]\\;',./`_+{}|:\"<>?~!@#$%^&*()"
	b.SetBytes(int64(len(input)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		var acc uint32
		for i := 0; i < len(input); i++ {
			mod, key, ok := CivKeyForASCII(input[i])
			acc += uint32(mod)<<16 | uint32(key)<<1
			if ok {
				acc++
			}
		}
		benchmarkCivKeySink = acc
	}
}

func BenchmarkParseCivSwitchPayload(b *testing.B) {
	path, size := benchmarkCivSwitchPayloadFile(b, 255, 8)
	b.SetBytes(size)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		payload, err := ParseCivSwitchPayload(path)
		if err != nil {
			b.Fatal(err)
		}
		benchmarkPayloadSink = payload
	}
}

func BenchmarkRunCivSwitchMacro(b *testing.B) {
	rows := benchmarkCivSwitchLines(32, 4)
	payload := &CivSwitchPayload{Lines: rows}
	for _, row := range rows {
		payload.Characters += len(row)
	}
	write := func(context.Context, int, [8]byte) error { return nil }
	sleep := func(context.Context, int) error { return nil }
	emit := func(line string) { benchmarkMacroEventSink += len(line) }
	var size int64
	for _, row := range rows {
		size += int64(len(row))
	}
	b.SetBytes(size)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		finished, cancelled := RunCivSwitchMacro(context.Background(), payload, write, sleep, emit)
		if !finished || cancelled {
			b.Fatal(finished, cancelled)
		}
		benchmarkMacroDoneSink = finished
	}
}

type benchmarkSentWriter struct {
	bytes int
}

func (w *benchmarkSentWriter) Write(p []byte) (int, error) {
	w.bytes += len(p)
	return len(p), nil
}

func BenchmarkKeyboardHelperSent(b *testing.B) {
	writer := &benchmarkSentWriter{}
	var buffer [64]byte
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		writeKeyboardSent(writer, i, &buffer)
	}
	benchmarkKeyboardSentSink = writer.bytes
}
