package diagnostics

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var (
	benchRedactSink  string
	benchSummarySink logSummary
	benchLogsSink    Logs
)

func TestSensitiveASCIIMatchesRegexp(t *testing.T) {
	for _, input := range []string{
		"token", "TOKEN", "pairing", "SeCrEt", "password", "authorization", "cookie", "account", "credential",
		"key", "KEY", "keychain", "monkey", "key_", "_key", "key1", "1key", "key key",
		"userid", "user id", "user_id", "user\nid", "userxid", "userxyid", "USER-ID",
		"privatekey", "private key", "private\nkey", "access-key", "apikey", "savedata", "save data",
		"start(", "START (", "start\t\f\r(", "start\v(", "restart (", "restart(",
		"\u212aey", "plain unicode café",
	} {
		if got, want := isSensitive(input), sensitive.MatchString(input); got != want {
			t.Errorf("isSensitive(%q) = %v, want %v", input, got, want)
		}
	}
}

func benchmarkSizedLog(lines []string, size int) string {
	var out strings.Builder
	out.Grow(size + len(lines[0]) + 1)
	for out.Len() < size {
		for _, line := range lines {
			out.WriteString(line)
			out.WriteByte('\n')
			if out.Len() >= size {
				break
			}
		}
	}
	return out.String()[:size]
}

func benchmarkPlainLog(size int) string {
	return benchmarkSizedLog([]string{
		"starting host probe on lane 7",
		"device interface report complete",
		"token=supersecret-value",
		"connected endpoint 192.0.2.1",
		"V=START(39380,192,0,2,1,1234)",
		"plain progress marker alpha omega",
		"password rotation notice",
		"verified transfer window without incident",
	}, size)
}

func benchmarkJSONLog(size int) string {
	return benchmarkSizedLog([]string{
		`{"error":"connection closed","message":"probe connected endpoint 192.0.2.1","stage":"verify","status":"failed","verified":false,"restored":true,"cleanedUp":false,"token":"secret-value","extra":"dropped"}`,
		`{"message":"normal progress through acquisition","status":"connected","verified":true}`,
		`{"error":"timeout waiting for console","stage":"input","restored":false,"accountId":"sensitive-value"}`,
	}, size)
}

func BenchmarkRedactPlainLogs(b *testing.B) {
	input := benchmarkPlainLog(256 * 1024)
	b.SetBytes(int64(len(input)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchRedactSink = Redact(input)
	}
}

func BenchmarkRedactJSONLogs(b *testing.B) {
	input := benchmarkJSONLog(256 * 1024)
	b.SetBytes(int64(len(input)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchRedactSink = Redact(input)
	}
}

func BenchmarkSummarize(b *testing.B) {
	input := benchmarkSizedLog([]string{
		"Connected console interface",
		"Verification FAILED after TIMEOUT",
		"Restored clean state",
		"Ordinary progress line",
	}, 256*1024)
	b.SetBytes(int64(len(input)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSummarySink = summarize(input)
	}
}

func BenchmarkCaptureAndRead(b *testing.B) {
	workspace := b.TempDir()
	support := b.TempDir()
	content := benchmarkPlainLog(256 * 1024)
	for _, source := range sources {
		path := filepath.Join(workspace, source.path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			b.Fatal(err)
		}
	}
	store := Store{Support: support}
	b.SetBytes(4 * 256 * 1024)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := store.Capture(workspace, "bench"); err != nil {
			b.Fatal(err)
		}
		var err error
		benchLogsSink, err = store.Read("bench")
		if err != nil {
			b.Fatal(err)
		}
	}
}
