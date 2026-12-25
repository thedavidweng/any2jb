// Package diagnostics keeps shareable evidence separate from private run artifacts.
package diagnostics

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/thedavidweng/any2jb/internal/manifest"
	"github.com/thedavidweng/any2jb/internal/session"
)

type (
	Store struct{ Support string }
	Logs  struct{ Host, USB, Pipeline, Acquisition string }
)

var (
	sensitive   = regexp.MustCompile(`(?i)token|pairing|secret|password|authorization|cookie|account|user.?id|private.?key|access.?key|api.?key|credential|save.?data|\bkey\b|START\s*\(`)
	identifiers = regexp.MustCompile(`(?i)\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b|\b(?:[0-9a-f]{2}[:-]){5}[0-9a-f]{2}\b|\b[A-Z]{2,4}[0-9]{8,}\b|\b(?:0x)?[0-9a-f]{16,}\b|\b[0-9]{8,}\b|(?:/Users/|/home/)[^\s"'<>]+`)

	allowedJSONKeys = []string{"error", "message", "stage", "status", "verified", "restored", "cleanedUp"}
	validStages     = []session.Stage{session.Idle, session.Inspecting, session.NeedsSetup, session.Ready, session.BootstrapSetup, session.PreparingHost, session.CivSwitchFetching, session.WaitingForInput, session.Inputting, session.WaitingForConsole, session.RunningExploit, session.Verifying, session.Verified, session.RetainedRPC, session.RunningTool, session.Finished, session.Failed, session.Indeterminate}
	validRecoveries = []session.Recovery{session.NoRecovery, session.CorrectSetup, session.RetrySafe, session.RestartConsole}
	summaryKeywords = []string{"failed", "error", "timeout", "closed", "connected", "restored", "verified"}
)

// Redact omits unknown JSON fields, whole sensitive lines and opaque identifiers.
// Raw binary/private save artifacts are never read.
func Redact(raw string) string {
	var out strings.Builder
	out.Grow(len(raw))
	rest := raw
	for {
		line, remaining, ok := strings.Cut(rest, "\n")
		redactLine(&out, line)
		if !ok {
			break
		}
		out.WriteByte('\n')
		rest = remaining
	}
	return out.String()
}

// isSensitive avoids regexp backtracking for ASCII logs and keeps Unicode inputs on the canonical expression.
func isSensitive(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] >= 0x80 {
			return sensitive.MatchString(value)
		}
	}
	return containsFoldASCII(value, "token") ||
		containsFoldASCII(value, "pairing") ||
		containsFoldASCII(value, "secret") ||
		containsFoldASCII(value, "password") ||
		containsFoldASCII(value, "authorization") ||
		containsFoldASCII(value, "cookie") ||
		containsFoldASCII(value, "account") ||
		containsFoldASCII(value, "credential") ||
		containsOptionalFoldASCII(value, "user", "id") ||
		containsOptionalFoldASCII(value, "private", "key") ||
		containsOptionalFoldASCII(value, "access", "key") ||
		containsOptionalFoldASCII(value, "api", "key") ||
		containsOptionalFoldASCII(value, "save", "data") ||
		containsKeyWordASCII(value) ||
		containsStartParenASCII(value)
}

func containsFoldASCII(value, needle string) bool {
	for i := 0; i+len(needle) <= len(value); i++ {
		if hasFoldAtASCII(value, i, needle) {
			return true
		}
	}
	return false
}

func containsOptionalFoldASCII(value, prefix, suffix string) bool {
	for i := 0; i+len(prefix) <= len(value); i++ {
		if !hasFoldAtASCII(value, i, prefix) {
			continue
		}
		end := i + len(prefix)
		if hasFoldAtASCII(value, end, suffix) || (end < len(value) && value[end] != '\n' && hasFoldAtASCII(value, end+1, suffix)) {
			return true
		}
	}
	return false
}

func hasFoldAtASCII(value string, offset int, needle string) bool {
	if offset+len(needle) > len(value) {
		return false
	}
	for i := 0; i < len(needle); i++ {
		c := value[offset+i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != needle[i] {
			return false
		}
	}
	return true
}

func containsKeyWordASCII(value string) bool {
	for i := 0; i+3 <= len(value); i++ {
		if hasFoldAtASCII(value, i, "key") && (i == 0 || !isWordByteASCII(value[i-1])) && (i+3 == len(value) || !isWordByteASCII(value[i+3])) {
			return true
		}
	}
	return false
}

func isWordByteASCII(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

func containsStartParenASCII(value string) bool {
	for i := 0; i+5 <= len(value); i++ {
		if !hasFoldAtASCII(value, i, "start") {
			continue
		}
		j := i + 5
		for j < len(value) && isRegexpSpaceASCII(value[j]) {
			j++
		}
		if j < len(value) && value[j] == '(' {
			return true
		}
	}
	return false
}

func isRegexpSpaceASCII(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r'
}

func redactLine(out *strings.Builder, line string) {
	trimmed := strings.TrimSpace(line)
	var object map[string]json.RawMessage
	if len(trimmed) > 0 && trimmed[0] == '{' && json.Unmarshal([]byte(line), &object) == nil && object != nil {
		safe := map[string]any{}
		for _, key := range allowedJSONKeys {
			if value, ok := object[key]; ok {
				var v any
				if json.Unmarshal(value, &v) == nil {
					switch x := v.(type) {
					case string:
						if !isSensitive(x) {
							safe[key] = identifiers.ReplaceAllString(x, "[redacted]")
						}
					case bool:
						safe[key] = x
					}
				}
			}
		}
		data, _ := json.Marshal(safe)
		out.Write(data)
		return
	}
	if isSensitive(line) || strings.HasPrefix(trimmed, `"`) || strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		out.WriteString("[sensitive line omitted]")
		return
	}
	out.WriteString(identifiers.ReplaceAllString(line, "[redacted]"))
}

var sources = []struct{ name, path string }{
	{"host", "host.log"},
	{"usb", "usb.log"},
	{"pipeline", "run.log"},
	{"acquisition", "switch2/acquisition.log"},
}

func validID(id string) bool {
	return id != "" && id != "." && id != ".." && filepath.Base(id) == id && !strings.ContainsAny(id, `/\`)
}

// Capture reads only known log files beneath an os.Root, never arbitrary artifacts.
// Sanitized copies outlive the private workspace's automatic teardown.
func (s Store) Capture(workspace, id string) error {
	if !validID(id) {
		return errors.New("invalid diagnostic run identity")
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return err
	}
	defer root.Close()
	dest := filepath.Join(s.Support, "diagnostics", id)
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return err
	}
	for _, source := range sources {
		info, err := root.Lstat(source.path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("diagnostic source is not a regular file")
		}
		f, err := root.Open(source.path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		info, err = f.Stat()
		if err != nil {
			f.Close()
			return err
		}
		if !info.Mode().IsRegular() {
			f.Close()
			return errors.New("diagnostic source is not a regular file")
		}
		const limit = 256 * 1024
		if info.Size() > limit {
			if _, err := f.Seek(-limit, io.SeekEnd); err != nil {
				f.Close()
				return err
			}
		}
		raw, err := io.ReadAll(io.LimitReader(f, limit))
		f.Close()
		if err != nil {
			return err
		}
		if info.Size() > limit {
			if i := bytes.IndexByte(raw, '\n'); i >= 0 {
				raw = raw[i+1:]
			} else {
				raw = nil
			}
		}
		if err := replaceLog(dest, source.name+".log", Redact(string(raw))); err != nil {
			return err
		}
	}
	return nil
}

func (s Store) Read(id string) (Logs, error) {
	if !validID(id) {
		return Logs{}, nil
	}
	var logs Logs
	for i, target := range []*string{&logs.Host, &logs.USB, &logs.Pipeline, &logs.Acquisition} {
		data, err := os.ReadFile(filepath.Join(s.Support, "diagnostics", id, sources[i].name+".log"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return Logs{}, err
		}
		*target = Redact(string(data))
	}
	return logs, nil
}

// Export uses an explicit schema, not a serialized snapshot or raw log archive.
// Free-form messages, paths, IDs, network addresses and unknown fields are excluded.
func (s Store) Export(ctx context.Context, snapshot session.Snapshot) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	logs, _, err := s.Refresh(snapshot.RunID)
	if err != nil {
		return "", err
	}
	m, err := manifest.Load()
	if err != nil {
		return "", err
	}
	host, revision := "", ""
	if p, err := m.Profile(snapshot.Profile.ID); err == nil {
		host, revision = p.ID, p.Revision
	}
	if !slices.Contains(validStages, snapshot.Stage) {
		snapshot.Stage = ""
	}
	if !slices.Contains(validRecoveries, snapshot.Recovery) {
		snapshot.Recovery = ""
	}
	dir := filepath.Join(s.Support, "support-bundles")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "support-*.zip")
	if err != nil {
		return "", err
	}
	z := zip.NewWriter(f)
	entry, err := z.Create("diagnostics.json")
	if err == nil {
		err = json.NewEncoder(entry).Encode(struct {
			Schema                                 int              `json:"schema"`
			Stage                                  session.Stage    `json:"stage"`
			Recovery                               session.Recovery `json:"recovery"`
			Outcome                                session.Outcome  `json:"verification"`
			Current, Total                         int
			Platform, Architecture, Host, Revision string
			Sources                                map[string]logSummary
		}{
			1, snapshot.Stage, snapshot.Recovery, snapshot.Outcome, snapshot.Current, snapshot.Total,
			runtime.GOOS, runtime.GOARCH, host, revision,
			map[string]logSummary{
				"host": summarize(logs.Host), "usb": summarize(logs.USB), "pipeline": summarize(logs.Pipeline), "acquisition": summarize(logs.Acquisition),
			},
		})
	}
	err = errors.Join(err, z.Close(), f.Close())
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func replaceLog(dir, name, value string) error {
	f, err := os.CreateTemp(dir, ".log-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.WriteString(value)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}

type logSummary struct {
	Lines        int
	Observations []string
}

// Fixed classifications preserve useful failure evidence without exporting text.
func summarize(log string) logSummary {
	summary := logSummary{}
	trimmed := strings.TrimSpace(log)
	if trimmed == "" {
		return summary
	}
	summary.Lines = strings.Count(trimmed, "\n") + 1
	lower := strings.ToLower(trimmed)
	for _, word := range summaryKeywords {
		if strings.Contains(lower, word) {
			summary.Observations = append(summary.Observations, word)
		}
	}
	return summary
}
