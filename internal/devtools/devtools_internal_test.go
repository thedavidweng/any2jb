package devtools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestTailWriteStaysBounded(t *testing.T) {
	tail := tail{limit: 8}
	write := func(value string) {
		t.Helper()
		n, err := tail.Write([]byte(value))
		if err != nil || n != len(value) {
			t.Fatalf("write = %d, %v", n, err)
		}
		if len(tail.buf) > tail.limit || cap(tail.buf) > tail.limit {
			t.Fatalf("tail len/cap = %d/%d, limit %d", len(tail.buf), cap(tail.buf), tail.limit)
		}
	}
	write("abc")
	write("defgh")
	if got := tail.String(); got != "abcdefgh" {
		t.Fatalf("tail = %q", got)
	}
	write("12345")
	if got := tail.String(); got != "fgh12345" {
		t.Fatalf("tail after overflow = %q", got)
	}
	write("0123456789")
	if got := tail.String(); got != "23456789" {
		t.Fatalf("tail after large write = %q", got)
	}
	write("")
	if got := tail.String(); got != "23456789" {
		t.Fatalf("tail after empty write = %q", got)
	}
}

func TestRunSupervisedClampsCapturedOutput(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is required")
	}
	lineLength := 800_000
	script := fmt.Sprintf("import sys; line='x'*%d; sys.stdout.write(line+'\\n'+line+'\\n'+line+'\\n')", lineLength)
	lines := 0
	output, err := runSupervised(context.Background(), exec.Command(python, "-B", "-c", script), func(string) { lines++ })
	if err != nil {
		t.Fatal(err)
	}
	if lines != 3 {
		t.Fatalf("consumed lines = %d", lines)
	}
	if len(output) != maxCapturedOutput {
		t.Fatalf("captured length = %d, want %d", len(output), maxCapturedOutput)
	}
	if strings.Count(output, "\n") != 2 {
		t.Fatalf("captured output must truncate the final line before its newline: %d newlines", strings.Count(output, "\n"))
	}
}

func TestDecodeLastJSONScansBackward(t *testing.T) {
	cases := []struct {
		name   string
		output string
		phase  string
	}{
		{"noise before frame", "noise\n{\"phase\":\"ready\"}\n", "ready"},
		{"whitespace around frame", " \n\t{\"phase\":\"stopped\"}  \n \n", "stopped"},
		{"last non-empty frame", "{\"phase\":\"ready\"}\n \n{\"phase\":\"stopped\"}\n", "stopped"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var state DNSwitchState
			if err := decodeLastJSON(tc.output, &state); err != nil {
				t.Fatal(err)
			}
			if state.Phase != tc.phase {
				t.Fatalf("phase = %q, want %q", state.Phase, tc.phase)
			}
		})
	}
	var state DNSwitchState
	if err := decodeLastJSON("{\"phase\":\"ready\"}\nnot-json", &state); err == nil {
		t.Fatal("an invalid final line must not fall back to an earlier frame")
	}
	if err := decodeLastJSON(" \n\t\n", &state); err == nil || err.Error() != "no JSON output" {
		t.Fatalf("empty output error = %v", err)
	}
}

func TestDecodeJSONStringKeepsTrailingDataError(t *testing.T) {
	var state DNSwitchState
	err := decodeJSONString("{\"phase\":\"ready\"} {\"phase\":\"stopped\"}", &state)
	if err == nil || err.Error() != "trailing JSON data" {
		t.Fatalf("trailing data error = %v", err)
	}
	err = decodeJSONString("true x", &state)
	if err == nil || err.Error() == "trailing JSON data" {
		t.Fatalf("type error must not become trailing data: %v", err)
	}
}

func legacyParseProgress(line string) (Progress, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), "@PROGRESS")
	if !ok {
		return Progress{}, false
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return Progress{}, false
	}
	var progress Progress
	if strings.Contains(fields[0], "=") {
		var message []string
		for _, field := range fields {
			key, value, ok := strings.Cut(field, "=")
			if !ok {
				continue
			}
			switch strings.ToLower(key) {
			case "stage":
				progress.Stage = value
			case "percent":
				progress.Percent = parsePercent(value)
			case "message":
				message = append(message, value)
			}
		}
		progress.Message = strings.Join(message, " ")
		return progress, true
	}
	progress.Stage = fields[0]
	if len(fields) > 1 {
		progress.Percent = parsePercent(fields[1])
		fields = fields[1:]
	}
	progress.Message = strings.Join(fields[1:], " ")
	return progress, true
}

func TestParseProgressMatchesLegacyForms(t *testing.T) {
	lines := []string{
		"@PROGRESS stage=Writing percent=99.5 message=packing message=romfs message=archive",
		"@PROGRESS STAGE=x PERCENT=150 MESSAGE=a MESSAGE=b",
		"@PROGRESS pack 42 romfs main",
		"@PROGRESS pack",
		"@PROGRESS pack not-a-percent message",
		"@PROGRESS =bad stage=first stage=second message=",
		"@PROGRESSstage=attached",
		" \t@PROGRESS \t stage=ws\r\npercent=1 message=x ",
		"@PROGRESS stage=unicode percent=1",
		"noise",
		"@PROGRESS",
	}
	for _, line := range lines {
		got, gotOK := parseProgress(line)
		want, wantOK := legacyParseProgress(line)
		if gotOK != wantOK || got != want {
			t.Errorf("%q: got %+v/%v, want %+v/%v", line, got, gotOK, want, wantOK)
		}
	}
}

func TestASCIIValidatorsMatchLegacyRegexes(t *testing.T) {
	hostnamePattern := regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)
	legacyHostname := func(hostname string) bool {
		if len(hostname) > 253 || hostname != strings.ToLower(hostname) {
			return false
		}
		for _, label := range strings.Split(hostname, ".") {
			if len(label) == 0 || len(label) > 63 || !hostnamePattern.MatchString(label) {
				return false
			}
		}
		return true
	}
	hostnames := []string{
		"a", "a-b", "ctest.p01.ctest.srv.nintendo.net", "0-0", "A", "a..b", ".a", "a.", "-a", "a-",
		strings.Repeat("a", 63), strings.Repeat("a", 64), strings.Repeat("a", 250) + ".cc", strings.Repeat("a", 251) + ".cc", "é", "a_b",
	}
	for _, hostname := range hostnames {
		if got, want := validDNSHostname(hostname), legacyHostname(hostname); got != want {
			t.Errorf("hostname %q: got %v, want %v", hostname, got, want)
		}
	}
	titlePattern := regexp.MustCompile(`^[0-9a-fA-F]{16}$`)
	for _, id := range []string{"0100000000010000", "abcdefABCDEF0123", "", "0100", "01000000000100000", "010000000001000g"} {
		if got, want := validTitleID(id), titlePattern.MatchString(id); got != want {
			t.Errorf("title id %q: got %v, want %v", id, got, want)
		}
	}
	modulePattern := regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*$`)
	for _, module := range []string{"PIL", "zstandard", "nup.cli", "_a.B2", "", "1abc", "a-b", "a b", "é"} {
		if got, want := validPythonModuleName(module), modulePattern.MatchString(module); got != want {
			t.Errorf("module %q: got %v, want %v", module, got, want)
		}
	}
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func TestRequireImportsBatchesMultiModuleChecks(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is required")
	}
	dir := t.TempDir()
	logPath := filepath.Join(dir, "calls.log")
	shim := filepath.Join(dir, "python")
	script := "#!/bin/sh\nprintf 'call\\n' >> " + shellQuote(logPath) + "\nexec " + shellQuote(python) + " \"$@\"\n"
	if err := os.WriteFile(shim, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	err = RequireImports(shim, os.Environ(), "sys", "any2jb_missing_one", "any2jb_missing_two")
	if err == nil || !strings.Contains(err.Error(), "any2jb_missing_one") || strings.Contains(err.Error(), "any2jb_missing_two") {
		t.Fatalf("missing module error = %v", err)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if calls := strings.Count(string(data), "call\n"); calls != 1 {
		t.Fatalf("python invocations = %d, want 1", calls)
	}
	err = RequireImports(shim, os.Environ(), "any2jb_missing_one", "bad-name")
	if err == nil || !strings.Contains(err.Error(), "any2jb_missing_one") {
		t.Fatalf("missing module must precede a later invalid name: %v", err)
	}
	err = RequireImports(shim, os.Environ(), "sys", "bad-name", "any2jb_missing_one")
	if err == nil || !strings.Contains(err.Error(), `invalid Python module name "bad-name"`) {
		t.Fatalf("invalid module error = %v", err)
	}
	data, err = os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if calls := strings.Count(string(data), "call\n"); calls != 3 {
		t.Fatalf("python invocations after ordering checks = %d, want 3", calls)
	}
}

func TestFirstMissingImportParsesOutput(t *testing.T) {
	modules := []string{"sys", "any2jb_missing_one", "any2jb_missing_two"}
	if name := firstMissingImport([]byte("noise\nany2jb_missing_one\n"), modules); name != "any2jb_missing_one" {
		t.Fatalf("missing import = %q", name)
	}
	if name := firstMissingImport([]byte("noise\r\nany2jb_missing_two\r\n"), modules); name != "any2jb_missing_two" {
		t.Fatalf("crlf missing import = %q", name)
	}
	if name := firstMissingImport([]byte("interpreter failed"), modules); name != "sys" {
		t.Fatalf("fallback missing import = %q", name)
	}
}

func TestReadySessionConsumesExitingProcessFailure(t *testing.T) {
	parseStarted := make(chan struct{})
	releaseParse := make(chan struct{})
	released := false
	defer func() {
		if !released {
			close(releaseParse)
		}
	}()
	cmd := exec.Command("/bin/sh", "-c", "printf 'failure\\n'; exit 1")
	result := make(chan error, 1)
	go func() {
		_, err := startReadySession(context.Background(), cmd, readySessionSpec[string]{
			timeout:           time.Minute,
			exitedBeforeReady: "exited before ready",
			timeoutMessage:    "ready timeout",
			parse: func(line string) (string, bool) {
				if line != "failure" {
					return "", false
				}
				close(parseStarted)
				<-releaseParse
				return line, true
			},
			classify: func(string) (bool, error) {
				return false, fmt.Errorf("reported failure")
			},
		})
		result <- err
	}()
	select {
	case <-parseStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("parser did not receive the final failure frame")
	}
	select {
	case err := <-result:
		t.Fatalf("returned before consuming the final failure frame: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	close(releaseParse)
	released = true
	select {
	case err := <-result:
		if err == nil || err.Error() != "reported failure" {
			t.Fatalf("error = %v, want reported failure", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ready session did not finish")
	}
}
