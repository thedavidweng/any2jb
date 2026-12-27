package transport

import (
	"context"
	"os"
	"strings"
	"testing"
)

var benchmarkText = strings.Repeat("PRINT \"HELLO, WORLD!\"\r\n  IF A=1 THEN GOTO @LOOP\n", 16)

var (
	benchmarkEncodeSink [][8]byte
	benchmarkPlanSink   [][][8]byte
	benchmarkTotalSink  int
)

func BenchmarkEncodeText(b *testing.B) {
	b.ReportAllocs()
	b.SetBytes(int64(len(benchmarkText)))
	for i := 0; i < b.N; i++ {
		reports, err := encodeText(benchmarkText)
		if err != nil {
			b.Fatal(err)
		}
		benchmarkEncodeSink = reports
	}
}

func BenchmarkBootstrapPlan(b *testing.B) {
	b.ReportAllocs()
	b.SetBytes(int64(len(benchmarkText)))
	for i := 0; i < b.N; i++ {
		plan, total, err := bootstrapPlan(benchmarkText)
		if err != nil {
			b.Fatal(err)
		}
		benchmarkPlanSink = plan
		benchmarkTotalSink = total
	}
}

func BenchmarkHelperAck(b *testing.B) {
	p := &helperProcess{lines: make(chan string, 1)}
	line := "MAC2JB_KEYBOARD_SENT 999999"
	ctx := context.Background()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		p.count = 999998
		p.lines <- line
		if err := p.ack(ctx); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkUSBAuditEvent(b *testing.B) {
	file, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { file.Close() })
	a := &usbAudit{file: file}
	if err := a.event("warmup", "count=0"); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := a.event("reports_delivered", "count=64"); err != nil {
			b.Fatal(err)
		}
	}
}
