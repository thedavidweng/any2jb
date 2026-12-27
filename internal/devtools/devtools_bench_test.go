package devtools

import (
	"testing"
)

const benchJSONOutput = `probe starting
noise line
{"phase":"ready","address":"127.0.0.1","hostname":"ctest.p01.ctest.srv.nintendo.net","acceptedHostnames":["ctest.p01.ctest.srv.nintendo.net"],"dnsPort":5353,"httpPort":8080,"controlPort":9090,"pid":1234,"startedAt":"2026-12-27T00:00:00Z","expiresAt":"2026-12-28T00:00:00Z","message":"listening"}
`

var (
	benchStringSink  string
	benchEventSink   bool
	benchIntSink     int
	benchProgressVal Progress
	benchDNSVal      DNSwitchEvent
	benchNSPVal      NSPBoxEvent
)

func BenchmarkDecodeLastJSON(b *testing.B) {
	for b.Loop() {
		var state DNSwitchState
		if err := decodeLastJSON(benchJSONOutput, &state); err != nil {
			b.Fatal(err)
		}
		benchStringSink = state.Phase
	}
}

func BenchmarkTailWrite(b *testing.B) {
	chunk := make([]byte, 3*stderrTail)
	for index := range chunk {
		chunk[index] = byte(index)
	}
	tail := tail{limit: stderrTail}
	for b.Loop() {
		tail.buf = nil
		n, err := tail.Write(chunk)
		if err != nil {
			b.Fatal(err)
		}
		benchIntSink = len(tail.buf) + n
	}
}

func BenchmarkParseProgress(b *testing.B) {
	line := "@PROGRESS stage=Writing percent=99.5 message=packing message=romfs message=archive"
	for b.Loop() {
		progress, ok := parseProgress(line)
		if !ok {
			b.Fatal("parseProgress rejected fixture")
		}
		benchProgressVal = progress
	}
}

func BenchmarkParseDNSwitchLine(b *testing.B) {
	line := `MAC2JB_DNSWITCH {"at":"2026-12-27T00:00:00Z","type":"dns","name":"ctest.p01.ctest.srv.nintendo.net","qtype":1,"rcode":0,"method":"GET","status":200,"message":"answered"}`
	for b.Loop() {
		event, ok := parseDNSwitchLine(line)
		if !ok {
			b.Fatal("parseDNSwitchLine rejected fixture")
		}
		benchDNSVal = event
	}
}

func BenchmarkParseNSPBoxEvent(b *testing.B) {
	line := `{"type":"progress","stage":"Building package","percent":80,"message":"compressing files","report":{"output":"/tmp/homebrew.nsp","title":"Fixture"}}`
	for b.Loop() {
		event, ok := parseNSPBoxEvent(line)
		if !ok {
			b.Fatal("parseNSPBoxEvent rejected fixture")
		}
		benchNSPVal = event
	}
}

func BenchmarkDNSwitchValidate(b *testing.B) {
	req := DNSwitchRequest{
		Address:  "192.168.1.20",
		Hostname: "ctest.p01.ctest.srv.nintendo.net",
		URL:      "https://example.com/landing?console=switch2",
		DNSPort:  5353,
		HTTPPort: 8080,
	}
	for b.Loop() {
		if err := req.validate(); err != nil {
			b.Fatal(err)
		}
	}
	benchEventSink = true
}
