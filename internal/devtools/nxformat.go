package devtools

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// NXFormatAction is one NXFormat operation. The values match the nxconvert
// subcommands mac2jb drives, except "status", which only verifies availability.
type NXFormatAction string

const (
	NXFormatInfo     NXFormatAction = "info"
	NXFormatContents NXFormatAction = "contents"
	NXFormatVerify   NXFormatAction = "verify"
	NXFormatPack     NXFormatAction = "pack"
	NXFormatStatus   NXFormatAction = "status"
)

// Progress is one @PROGRESS report from nxconvert.
type Progress struct {
	Stage   string
	Percent float64
	Message string
}

// NXFormatRequest is one NXFormat invocation. Input is an absolute .nx file, or
// for NXFormatPack an extracted dump folder or a .nup file. Output is the
// absolute .nx destination and is required for NXFormatPack only.
type NXFormatRequest struct {
	Action NXFormatAction
	Input  string
	Output string
}

// NXFormatResult carries captured output and, after a pack, the saved path.
type NXFormatResult struct {
	Output string
	Saved  string
}

// RunNXFormat inspects or packs one .nx archive. Only NXFormatPack writes, and
// it never overwrites an existing file or its own input.
func (c Config) RunNXFormat(ctx context.Context, req NXFormatRequest, onProgress func(Progress)) (NXFormatResult, error) {
	binary, err := c.nxconvert()
	if err != nil {
		return NXFormatResult{}, err
	}
	report := func(line string) {
		if onProgress == nil {
			return
		}
		if progress, ok := parseProgress(line); ok {
			onProgress(progress)
		}
	}
	switch req.Action {
	case NXFormatStatus:
		return NXFormatResult{Output: "nxconvert is ready"}, nil
	case NXFormatInfo, NXFormatContents, NXFormatVerify:
		input, err := nxArchive(req.Input)
		if err != nil {
			return NXFormatResult{}, err
		}
		output, err := c.execNXFormat(ctx, binary, []string{string(req.Action), input}, report)
		return NXFormatResult{Output: output}, err
	case NXFormatPack:
		return c.packNXFormat(ctx, binary, req, report)
	default:
		return NXFormatResult{}, fmt.Errorf("unknown NXFormat operation %q; choose info, contents, verify or pack", req.Action)
	}
}

// packNXFormat writes a new .nx archive beside the caller's destination,
// verifies it, and only then links it into place.
func (c Config) packNXFormat(ctx context.Context, binary string, req NXFormatRequest, report func(string)) (NXFormatResult, error) {
	source, err := filepath.Abs(req.Input)
	if err != nil {
		return NXFormatResult{}, err
	}
	destination, err := filepath.Abs(req.Output)
	if err != nil {
		return NXFormatResult{}, err
	}
	if source == destination {
		return NXFormatResult{}, errors.New("the .nx destination must differ from the source")
	}
	if _, err := newOutputWithExt(destination, ".nx", outputPathMessages{
		choose:    "choose a .nx destination",
		extension: "choose a .nx destination",
		exists:    "the .nx destination already exists",
		parent:    "the destination folder is missing",
	}); err != nil {
		return NXFormatResult{}, err
	}
	stat, err := os.Lstat(source)
	if err != nil {
		return NXFormatResult{}, errors.New("choose an extracted dump folder or a .nup file")
	}
	var command []string
	switch {
	case stat.IsDir() && stat.Mode()&os.ModeSymlink == 0:
		command = []string{"pack-tree", source}
	case stat.Mode().IsRegular() && strings.EqualFold(filepath.Ext(source), ".nup"):
		command = []string{"pack-nup", source}
	default:
		return NXFormatResult{}, errors.New("choose an extracted dump folder or a .nup file")
	}
	suffix, err := randomSuffix()
	if err != nil {
		return NXFormatResult{}, err
	}
	temporary := destination + ".mac2jb-" + suffix + ".partial.nx"
	defer os.Remove(temporary)
	command = append(command, temporary, "--platform", "switch2", "--no-trail", "--frontend")
	if _, err := c.execNXFormat(ctx, binary, command, report); err != nil {
		return NXFormatResult{}, err
	}
	if info, err := os.Lstat(temporary); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return NXFormatResult{}, errors.New("nxconvert did not produce an archive")
	}
	if _, err := c.execNXFormat(ctx, binary, []string{"verify", temporary}, report); err != nil {
		return NXFormatResult{}, err
	}
	if err := os.Link(temporary, destination); err != nil {
		if errors.Is(err, os.ErrExist) {
			return NXFormatResult{}, errors.New("the .nx destination already exists")
		}
		return NXFormatResult{}, err
	}
	return NXFormatResult{Saved: destination}, nil
}

func (c Config) execNXFormat(ctx context.Context, binary string, args []string, report func(string)) (string, error) {
	cmd := exec.Command(binary, args...)
	cmd.Dir = c.ToolRoot
	return runSupervised(ctx, cmd, report)
}

// nxArchive validates an existing .nx file.
func nxArchive(path string) (string, error) {
	return existingRegularWithExt(path, ".nx", "choose an existing .nx file", "the selected .nx file is missing or unsafe")
}

// parseProgress reads one "@PROGRESS" line. nxconvert reports either
// key=value pairs ("@PROGRESS stage=pack percent=42 message=romfs") or a
// positional form ("@PROGRESS pack 42 romfs"); both are accepted.
func parseProgress(line string) (Progress, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), "@PROGRESS")
	if !ok {
		return Progress{}, false
	}
	scanner := fieldScanner{input: rest}
	first, ok := scanner.next()
	if !ok {
		return Progress{}, false
	}
	var progress Progress
	message := progressMessage{capacity: len(rest)}
	if strings.Contains(first, "=") {
		field := first
		for {
			if key, value, ok := strings.Cut(field, "="); ok {
				switch {
				case asciiLowerEqual(key, "stage"):
					progress.Stage = value
				case asciiLowerEqual(key, "percent"):
					progress.Percent = parsePercent(value)
				case asciiLowerEqual(key, "message"):
					message.add(value)
				}
			}
			var more bool
			field, more = scanner.next()
			if !more {
				break
			}
		}
		progress.Message = message.string()
		return progress, true
	}
	progress.Stage = first
	if percent, ok := scanner.next(); ok {
		progress.Percent = parsePercent(percent)
	}
	for field, ok := scanner.next(); ok; field, ok = scanner.next() {
		message.add(field)
	}
	progress.Message = message.string()
	return progress, true
}

type progressMessage struct {
	first    string
	builder  strings.Builder
	count    int
	capacity int
}

func (m *progressMessage) add(value string) {
	if m.count == 0 {
		m.first = value
	} else {
		if m.count == 1 {
			m.builder.Grow(m.capacity)
			m.builder.WriteString(m.first)
		}
		m.builder.WriteByte(' ')
		m.builder.WriteString(value)
	}
	m.count++
}

func (m *progressMessage) string() string {
	if m.count == 1 {
		return m.first
	}
	if m.count > 1 {
		return m.builder.String()
	}
	return ""
}

type fieldScanner struct {
	input  string
	offset int
}

func (s *fieldScanner) next() (string, bool) {
	input := s.input
	offset := s.offset
	for offset < len(input) {
		char := input[offset]
		if char == ' ' || char >= '\t' && char <= '\r' {
			offset++
			continue
		}
		if char < utf8.RuneSelf {
			break
		}
		width, space := unicodeWhitespaceAt(input, offset)
		if !space {
			break
		}
		offset += width
	}
	if offset == len(input) {
		s.offset = offset
		return "", false
	}
	start := offset
	for offset < len(input) {
		char := input[offset]
		if char < utf8.RuneSelf {
			if char == ' ' || char >= '\t' && char <= '\r' {
				break
			}
			offset++
			continue
		}
		width, space := unicodeWhitespaceAt(input, offset)
		if space {
			break
		}
		offset += width
	}
	s.offset = offset
	return input[start:offset], true
}

func unicodeWhitespaceAt(input string, offset int) (int, bool) {
	char, width := utf8.DecodeRuneInString(input[offset:])
	return width, unicode.IsSpace(char)
}

func asciiLowerEqual(value, lower string) bool {
	if len(value) != len(lower) {
		return false
	}
	for index := 0; index < len(value); index++ {
		char := value[index]
		if char >= 'A' && char <= 'Z' {
			char += 'a' - 'A'
		}
		if char != lower[index] {
			return false
		}
	}
	return true
}

func parsePercent(value string) float64 {
	percent, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(value), "%"), 64)
	if err != nil {
		return 0
	}
	return min(max(percent, 0), 100)
}

func randomSuffix() (string, error) {
	buffer := make([]byte, 5)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}
