package usbgadget

import (
	"context"
	"errors"
	"os"
	"strconv"
)

const (
	MaxCivSwitchPayloadBytes = 131072
	MaxCivSwitchPayloadLines = 256
	MaxCivSwitchLineBytes    = 254

	civKeyHoldMS    = 40
	civKeyGapMS     = 40
	civEnterHoldMS  = 40
	civEnterGapMS   = 200
	civPreAWaitMS   = 800
	civPostAWaitMS  = 1200
	civAPressMS     = 50
	civPreambleA    = 5
	civPreambleGap  = 800
	civEscToAWaitMS = 800
)

type CivSwitchPayload struct {
	Lines       []string
	Characters  int
	EstimatedMS int64
}

type civKeyEntry struct {
	modifier uint8
	key      uint8
	ok       bool
}

var civASCIIKeys = buildCivASCIIKeys()

func buildCivASCIIKeys() [128]civKeyEntry {
	var keys [128]civKeyEntry
	for c := byte('a'); c <= 'z'; c++ {
		keys[c] = civKeyEntry{modifier: 0, key: 4 + c - 'a', ok: true}
	}
	for c := byte('A'); c <= 'Z'; c++ {
		keys[c] = civKeyEntry{modifier: 2, key: 4 + c - 'A', ok: true}
	}
	for c := byte('1'); c <= '9'; c++ {
		keys[c] = civKeyEntry{modifier: 0, key: 30 + c - '1', ok: true}
	}
	keys['0'] = civKeyEntry{modifier: 0, key: 39, ok: true}
	keys[' '] = civKeyEntry{modifier: 0, key: 44, ok: true}
	keys['\t'] = civKeyEntry{modifier: 0, key: 43, ok: true}

	const (
		plain   = "-=[]\\;',./`"
		shifted = "_+{}|:\"<>?~"
	)
	punctKeys := [...]uint8{45, 46, 47, 48, 49, 51, 52, 54, 55, 56, 53}
	for i := 0; i < len(punctKeys); i++ {
		keys[plain[i]] = civKeyEntry{modifier: 0, key: punctKeys[i], ok: true}
		keys[shifted[i]] = civKeyEntry{modifier: 2, key: punctKeys[i], ok: true}
	}
	const shiftDigits = "!@#$%^&*()"
	for i := 0; i < len(shiftDigits); i++ {
		key := uint8(30 + i)
		if i == 9 {
			key = 39
		}
		keys[shiftDigits[i]] = civKeyEntry{modifier: 2, key: key, ok: true}
	}
	return keys
}

// CivKeyForASCII matches civswitch-hid.c key_for_ascii identically.
func CivKeyForASCII(c byte) (modifier, key uint8, ok bool) {
	if c >= 128 {
		return 0, 0, false
	}
	entry := civASCIIKeys[c]
	return entry.modifier, entry.key, entry.ok
}

// ParseCivSwitchPayload implements the exact bounds, ASCII check, and duration
// estimator from pinned mac2jb civswitch-hid.c load_payload.
func ParseCivSwitchPayload(path string) (*CivSwitchPayload, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > MaxCivSwitchPayloadBytes {
		return nil, errors.New("CivSwitch chat payload is invalid or unreadable")
	}
	data, err := os.ReadFile(path)
	if err != nil || int64(len(data)) != info.Size() {
		return nil, errors.New("CivSwitch chat payload is invalid or unreadable")
	}
	p := &CivSwitchPayload{
		EstimatedMS: civPreambleA * (civAPressMS + civPreambleGap),
	}
	start := 0
	lineLen := 0
	var previous uint8
	finishLine := func(end int, hasNext bool) error {
		if lineLen == 0 || lineLen > MaxCivSwitchLineBytes || len(p.Lines) == MaxCivSwitchPayloadLines {
			return errors.New("CivSwitch chat payload is invalid or unreadable")
		}
		p.Lines = append(p.Lines, string(data[start:end]))
		p.Characters += lineLen
		p.EstimatedMS += civKeyHoldMS + civEscToAWaitMS + civAPressMS + civPostAWaitMS +
			2*civEnterHoldMS + civEnterGapMS
		if hasNext {
			p.EstimatedMS += civPreAWaitMS + civAPressMS + civPostAWaitMS
		}
		lineLen = 0
		previous = 0
		return nil
	}
	pendingCR := false
	for index := 0; index < len(data); index++ {
		c := data[index]
		if pendingCR {
			if c != '\n' {
				return nil, errors.New("CivSwitch chat payload is invalid or unreadable")
			}
			pendingCR = false
			if err := finishLine(index-1, index+1 < len(data)); err != nil {
				return nil, err
			}
			start = index + 1
			continue
		}
		if c == '\n' {
			if err := finishLine(index, index+1 < len(data)); err != nil {
				return nil, err
			}
			start = index + 1
			continue
		}
		if c == '\r' {
			pendingCR = true
			continue
		}
		_, key, ok := CivKeyForASCII(c)
		if !ok {
			return nil, errors.New("CivSwitch chat payload is invalid or unreadable")
		}
		if lineLen > 0 && key == previous {
			p.EstimatedMS += civKeyGapMS
		}
		previous = key
		lineLen++
		p.EstimatedMS += civKeyHoldMS
	}
	if pendingCR {
		if err := finishLine(len(data)-1, false); err != nil {
			return nil, err
		}
	} else if start < len(data) {
		if err := finishLine(len(data), false); err != nil {
			return nil, err
		}
	}
	if len(p.Lines) == 0 {
		return nil, errors.New("CivSwitch chat payload is invalid or unreadable")
	}
	return p, nil
}

func appendCivSwitchLineFrame(dst []byte, eventType string, line, total, completed int) []byte {
	dst = append(dst, "MAC2JB_CIVSWITCH {\"type\":\""...)
	dst = append(dst, eventType...)
	dst = append(dst, "\",\"line\":"...)
	dst = strconv.AppendInt(dst, int64(line), 10)
	dst = append(dst, ",\"total\":"...)
	dst = strconv.AppendInt(dst, int64(total), 10)
	dst = append(dst, ",\"completed\":"...)
	dst = strconv.AppendInt(dst, int64(completed), 10)
	return append(dst, '}')
}

// RunCivSwitchMacro drives the exact composite gamepad (iface 0) + keyboard
// (iface 1) report sequence and MAC2JB_CIVSWITCH progress events from civswitch-hid.c.
func RunCivSwitchMacro(
	ctx context.Context,
	payload *CivSwitchPayload,
	write func(ctx context.Context, iface int, report [8]byte) error,
	sleepMS func(ctx context.Context, ms int) error,
	emit func(line string),
) (finished, cancelled bool) {
	curPad := NeutralGamepadReport
	curKbd := NeutralKeyboardReport

	setState := func(pad, kbd [8]byte) bool {
		if ctx.Err() != nil {
			return false
		}
		if pad != curPad {
			if err := write(ctx, 0, pad); err != nil {
				return false
			}
			curPad = pad
		}
		if kbd != curKbd {
			if err := write(ctx, 1, kbd); err != nil {
				return false
			}
			curKbd = kbd
		}
		return ctx.Err() == nil
	}
	neutral := func() bool { return setState(NeutralGamepadReport, NeutralKeyboardReport) }
	step := func(pad, kbd [8]byte, ms int) bool {
		if !setState(pad, kbd) {
			return false
		}
		if err := sleepMS(ctx, ms); err != nil {
			return false
		}
		return ctx.Err() == nil
	}
	aPress := func() bool {
		pad := NeutralGamepadReport
		pad[0] = 4
		return step(pad, NeutralKeyboardReport, civAPressMS)
	}
	keyPress := func(mod, key uint8, ms int) bool {
		return step(NeutralGamepadReport, [8]byte{mod, 0, key}, ms)
	}
	waitNeutral := func(ms int) bool {
		if !neutral() {
			return false
		}
		if err := sleepMS(ctx, ms); err != nil {
			return false
		}
		return ctx.Err() == nil
	}

	for i := 0; i < civPreambleA; i++ {
		if !aPress() || !waitNeutral(civPreambleGap) {
			return false, ctx.Err() != nil
		}
	}
	total := len(payload.Lines)
	var frame [128]byte
	for i, line := range payload.Lines {
		emit(string(appendCivSwitchLineFrame(frame[:0], "line-start", i+1, total, i)))
		if !keyPress(0, 41, civKeyHoldMS) || !waitNeutral(civEscToAWaitMS) ||
			!aPress() || !waitNeutral(civPostAWaitMS) {
			return false, ctx.Err() != nil
		}
		var previous uint8
		for j := 0; j < len(line); j++ {
			mod, key, ok := CivKeyForASCII(line[j])
			if !ok {
				return false, false
			}
			if j > 0 && key == previous && !waitNeutral(civKeyGapMS) {
				return false, ctx.Err() != nil
			}
			if !keyPress(mod, key, civKeyHoldMS) {
				return false, ctx.Err() != nil
			}
			previous = key
		}
		if !keyPress(0, 40, civEnterHoldMS) || !waitNeutral(civEnterGapMS) ||
			!keyPress(0, 40, civEnterHoldMS) {
			return false, ctx.Err() != nil
		}
		emit(string(appendCivSwitchLineFrame(frame[:0], "line-complete", i+1, total, i+1)))
		if i+1 < total {
			if !waitNeutral(civPreAWaitMS) || !aPress() || !waitNeutral(civPostAWaitMS) {
				return false, ctx.Err() != nil
			}
		}
	}
	if !neutral() {
		return false, ctx.Err() != nil
	}
	return true, false
}
