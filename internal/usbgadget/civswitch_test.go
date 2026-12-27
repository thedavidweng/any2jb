package usbgadget_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/thedavidweng/any2jb/internal/usbgadget"
)

func referenceCivKeyForASCII(c byte) (modifier, key uint8, ok bool) {
	if c >= 'a' && c <= 'z' {
		return 0, 4 + c - 'a', true
	}
	if c >= 'A' && c <= 'Z' {
		return 2, 4 + c - 'A', true
	}
	if c >= '1' && c <= '9' {
		return 0, 30 + c - '1', true
	}
	if c == '0' {
		return 0, 39, true
	}
	if c == ' ' {
		return 0, 44, true
	}
	if c == '\t' {
		return 0, 43, true
	}
	const (
		plain   = "-=[]\\;',./`"
		shifted = "_+{}|:\"<>?~"
	)
	punctKeys := [...]uint8{45, 46, 47, 48, 49, 51, 52, 54, 55, 56, 53}
	for i := 0; i < len(punctKeys); i++ {
		if c == plain[i] {
			return 0, punctKeys[i], true
		}
		if c == shifted[i] {
			return 2, punctKeys[i], true
		}
	}
	const shiftDigits = "!@#$%^&*()"
	for i := 0; i < len(shiftDigits); i++ {
		if c == shiftDigits[i] {
			if i == 9 {
				return 2, 39, true
			}
			return 2, uint8(30 + i), true
		}
	}
	return 0, 0, false
}

func referenceParseCivSwitchPayload(data []byte) (lines []string, characters int, estimatedMS int64, ok bool) {
	start := 0
	for index := 0; index <= len(data); index++ {
		if index < len(data) && data[index] != '\n' {
			continue
		}
		end := index
		if end > start && data[end-1] == '\r' {
			end--
		}
		if end == start && index == len(data) && start == len(data) {
			break
		}
		if end == start || end-start > usbgadget.MaxCivSwitchLineBytes || len(lines) == usbgadget.MaxCivSwitchPayloadLines {
			return nil, 0, 0, false
		}
		for j := start; j < end; j++ {
			if _, _, valid := referenceCivKeyForASCII(data[j]); !valid {
				return nil, 0, 0, false
			}
		}
		line := string(data[start:end])
		lines = append(lines, line)
		characters += len(line)
		start = index + 1
	}
	if len(lines) == 0 {
		return nil, 0, 0, false
	}
	estimatedMS = 5 * (50 + 800)
	for i, row := range lines {
		estimatedMS += int64(40 + 800 + 50 + 1200 + len(row)*40 + 2*40 + 200)
		var previous uint8
		for j := 0; j < len(row); j++ {
			_, key, _ := referenceCivKeyForASCII(row[j])
			if j > 0 && key == previous {
				estimatedMS += 40
			}
			previous = key
		}
		if i+1 < len(lines) {
			estimatedMS += 800 + 50 + 1200
		}
	}
	return lines, characters, estimatedMS, true
}

func TestCivKeyForASCIIMatchesReferenceForEveryByte(t *testing.T) {
	for value := 0; value < 256; value++ {
		c := byte(value)
		mod, key, ok := usbgadget.CivKeyForASCII(c)
		wantMod, wantKey, wantOK := referenceCivKeyForASCII(c)
		if mod != wantMod || key != wantKey || ok != wantOK {
			t.Errorf("CivKeyForASCII(0x%02x) = (%d, %d, %v), want (%d, %d, %v)", c, mod, key, ok, wantMod, wantKey, wantOK)
		}
	}
}

func TestParseCivSwitchPayloadMatchesReferenceSemantics(t *testing.T) {
	longLine := strings.Repeat("a", usbgadget.MaxCivSwitchLineBytes)
	tooLongLine := strings.Repeat("a", usbgadget.MaxCivSwitchLineBytes+1)
	maxLines := strings.Repeat("a\n", usbgadget.MaxCivSwitchPayloadLines)
	tooManyLines := strings.Repeat("a\n", usbgadget.MaxCivSwitchPayloadLines+1)
	cases := map[string]string{
		"lf trailing":         "abc\n",
		"lf final":            "abc",
		"crlf":                "abc\r\ndef\r\n",
		"final cr":            "abc\r",
		"repeats":             "aa BB 11 ))\nzz\t!!\n",
		"longest line":        longLine,
		"empty middle":        "abc\n\ndef",
		"empty final":         "abc\n\n",
		"lone cr middle":      "ab\rcd\n",
		"double crlf":         "abc\r\r\n",
		"invalid byte":        "abc\x80\n",
		"nul byte":            "abc\x00\n",
		"too long":            tooLongLine,
		"max lines":           maxLines,
		"too many lines":      tooManyLines,
		"only newline":        "\n",
		"only cr newline":     "\r\n",
		"tab and punctuation": "\t_ + {} | : \" < > ? ~\n",
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "payload.txt")
			if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
				t.Fatal(err)
			}
			got, gotErr := usbgadget.ParseCivSwitchPayload(path)
			wantLines, wantCharacters, wantEstimatedMS, wantOK := referenceParseCivSwitchPayload([]byte(input))
			if (gotErr == nil) != wantOK {
				t.Fatalf("ParseCivSwitchPayload error = %v, reference valid = %v", gotErr, wantOK)
			}
			if !wantOK {
				return
			}
			if !reflect.DeepEqual(got.Lines, wantLines) || got.Characters != wantCharacters || got.EstimatedMS != wantEstimatedMS {
				t.Fatalf("ParseCivSwitchPayload = (%q, %d, %d), want (%q, %d, %d)", got.Lines, got.Characters, got.EstimatedMS, wantLines, wantCharacters, wantEstimatedMS)
			}
		})
	}
}

func TestRunCivSwitchMacroProgressFrames(t *testing.T) {
	payload := &usbgadget.CivSwitchPayload{Lines: []string{"a"}}
	var events []string
	finished, cancelled := usbgadget.RunCivSwitchMacro(context.Background(), payload,
		func(context.Context, int, [8]byte) error { return nil },
		func(context.Context, int) error { return nil },
		func(line string) { events = append(events, line) },
	)
	if !finished || cancelled {
		t.Fatalf("RunCivSwitchMacro = (%v, %v), want (true, false)", finished, cancelled)
	}
	want := []string{
		`MAC2JB_CIVSWITCH {"type":"line-start","line":1,"total":1,"completed":0}`,
		`MAC2JB_CIVSWITCH {"type":"line-complete","line":1,"total":1,"completed":1}`,
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
}
