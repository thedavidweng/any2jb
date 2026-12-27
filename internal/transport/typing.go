package transport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/thedavidweng/any2jb/internal/engine"
	"github.com/thedavidweng/any2jb/internal/session"
)

func (d *Darwin) send(ctx context.Context, run session.Run, action session.InputAction, host session.PreparedHost, report session.Report) (err error) {
	if d.options.Confirm == nil {
		return errors.New("USB input requires explicit console acknowledgement")
	}
	if action == session.Bootstrap {
		return d.bootstrap(ctx, run, report)
	}
	var commands []string
	workspace := ""
	switch action {
	case session.Save:
		if !programName(run.Profile.SaveName) {
			return errors.New("invalid bootstrap save name")
		}
		command := "SAVE \"" + run.Profile.SaveName + "\""
		if run.Edition == "demo" {
			command = "PRGEDIT 0:C$=\"\":FOR I=0 TO PRGSIZE(0)-1:C$=C$+PRGGET$() :NEXT:SAVEV \"TXT:" + run.Profile.SaveName + "\",C$"
		}
		commands = []string{command}
	case session.Launch:
		p, err := engine.PairingFor(host, run)
		if err != nil {
			return errors.New("USB command lacks matching host pairing")
		}
		workspace = p.Workspace
		if !programName(run.Profile.SaveName) {
			return errors.New("invalid bootstrap save name")
		}
		load := "LOAD \"TXT:" + run.Profile.SaveName + "\""
		if run.Edition == "demo" {
			load = "PRGEDIT 0:LOADV \"TXT:" + run.Profile.SaveName + "\" OUT C$:PRGSET C$"
		}
		commands = []string{load, "RUN", "REMOVE NSR,&H60000000,&H3FFFFFFF", p.Command}
	default:
		return errors.New("unsupported keyboard action")
	}
	// Validate all text before opening USB. Pairing text is never reported.
	for _, text := range commands {
		if _, err := encodeText(text + "\n"); err != nil {
			return err
		}
	}
	k, err := d.openKeyboard(ctx, run, report, workspace)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, closeWithTimeout(k.p))
	}()
	launchSteps := [...]ConsoleStep{LoadCommand, RunCommand, RemoveCommand, StartCommand}
	var launchWaits [3]int
	if action == session.Launch {
		_, timing := d.settings()
		launchWaits = [...]int{timing.LoadMS, timing.RunMS, timing.RemoveMS}
	}
	for i, text := range commands {
		step := SaveCommand
		if action == session.Launch {
			step = launchSteps[i]
		}
		if err := d.options.Confirm(ctx, run, step); err != nil {
			return err
		}
		report(session.Progress{Current: i, Total: len(commands), SideEffect: true})
		if err := d.typeText(ctx, k, text+"\n"); err != nil {
			return err
		}
		if action == session.Launch && i == 0 {
			// Upstream commands.c:241-246 auto-confirms after a fixed wait.
			// Keep the same key sequence, but require an observed prompt first.
			if err := d.options.Confirm(ctx, run, LoadPrompt); err != nil {
				return err
			}
			if err := d.typeText(ctx, k, "\n"); err != nil {
				return err
			}
		}
		report(session.Progress{Current: i + 1, Total: len(commands), SideEffect: true})
		if err := k.p.audit.event("command_complete", fmt.Sprintf("completed=%d total=%d", i+1, len(commands))); err != nil {
			return err
		}
		if action == session.Launch && i < 3 {
			if err := sleep(ctx, launchWaits[i]); err != nil {
				return err
			}
		}
	}
	return nil
}

func programName(s string) bool {
	if len(s) < 1 || len(s) > 16 {
		return false
	}
	for _, c := range s {
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}

func (d *Darwin) bootstrap(ctx context.Context, run session.Run, report session.Report) (err error) {
	if d.options.Bootstrap == nil {
		return errors.New("matching bootstrap loader unavailable")
	}
	text, err := d.options.Bootstrap(run)
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(text))
	if hex.EncodeToString(sum[:]) != run.Profile.BootstrapSHA256 {
		return errors.New("profile/edition bootstrap digest mismatch")
	}
	plan, total, err := bootstrapPlan(text)
	if err != nil {
		return err
	}
	if err := d.options.Confirm(ctx, run, EditorFocus); err != nil {
		return err
	}
	k, err := d.OpenKeyboard(ctx, run, report)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, closeWithTimeout(k.p))
	}()
	report(session.Progress{Total: len(plan), SideEffect: true})
	started, sent := time.Now(), 0
	for i, line := range plan {
		for _, stroke := range line {
			if err := d.stroke(ctx, k, stroke); err != nil {
				return err
			}
			sent++
		}
		left := time.Duration(0)
		if sent > 0 {
			left = time.Since(started) / time.Duration(sent) * time.Duration(total-sent)
		}
		report(session.Progress{
			Current: i + 1, Total: len(plan), SideEffect: true,
			Remaining: left, HasEstimate: sent > 0,
		})
		if err := k.p.auditLine(i+1, len(plan), left); err != nil {
			return err
		}
	}
	return nil
}

// Match sender.c's inherited-space editor correction. Keyboard SENT events
// acknowledge every down/up report, so line progress never advances on a timer.
func bootstrapPlan(text string) ([][][8]byte, int, error) {
	if text == "" {
		return nil, 0, errors.New("bootstrap is empty")
	}
	plan, total, inherited := make([][][8]byte, 0, len(text)/64+1), 0, 0
	for start := 0; start < len(text); {
		desired := 0
		for start+desired < len(text) && text[start+desired] == ' ' {
			desired++
		}
		bodyStart := start + desired
		lineEnd := bodyStart
		for lineEnd < len(text) {
			if text[lineEnd] == '\n' {
				lineEnd++
				break
			}
			if text[lineEnd] == '\r' && lineEnd+1 < len(text) && text[lineEnd+1] == '\n' {
				lineEnd += 2
				break
			}
			lineEnd++
		}
		correction := inherited - desired
		if correction < 0 {
			correction = -correction
		}
		strokes := make([][8]byte, correction+lineEnd-bodyStart)
		used := 0
		for inherited > desired {
			strokes[used] = [8]byte{0, 0, 42}
			used++
			inherited--
		}
		for inherited < desired {
			strokes[used] = [8]byte{0, 0, 44}
			used++
			inherited++
		}
		encoded, err := encodeIntoNormalized(strokes[used:], text[bodyStart:lineEnd])
		if err != nil {
			return nil, 0, err
		}
		used += encoded
		if used == 0 {
			strokes = nil
		} else {
			strokes = strokes[:used]
		}
		total += used
		plan = append(plan, strokes)
		start = lineEnd
	}
	return plan, total, nil
}

// sleep is every keyboard wait; parity tests replace it with a virtual clock.
var sleep = pause

func pause(ctx context.Context, ms int) error {
	if ms == 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (d *Darwin) typeText(ctx context.Context, k *Keyboard, text string) error {
	reports, err := encodeText(text)
	if err != nil {
		return err
	}
	for _, report := range reports {
		if err := d.stroke(ctx, k, report); err != nil {
			return err
		}
	}
	return nil
}

func (d *Darwin) stroke(ctx context.Context, k *Keyboard, report [8]byte) error {
	_, timing := d.settings()
	if err := k.Send(ctx, report); err != nil {
		return err
	}
	if err := sleep(ctx, timing.HoldMS); err != nil {
		return err
	}
	if err := k.Send(ctx, [8]byte{}); err != nil {
		return err
	}
	if err := sleep(ctx, timing.GapMS); err != nil {
		return err
	}
	if report[2] == 40 {
		return sleep(ctx, timing.EnterMS)
	}
	return nil
}

type hidKeyEntry struct {
	key, mods byte
}

var asciiHID = func() (table [128]hidKeyEntry) {
	for c := byte('a'); c <= 'z'; c++ {
		table[c] = hidKeyEntry{c - 'a' + 4, 2}
	}
	for c := byte('A'); c <= 'Z'; c++ {
		table[c] = hidKeyEntry{c - 'A' + 4, 0}
	}
	for c := byte('1'); c <= '9'; c++ {
		table[c] = hidKeyEntry{c - '1' + 30, 0}
	}
	table['0'] = hidKeyEntry{39, 0}
	for i, c := range "!@#$%^&*()" {
		key := byte(30 + i)
		if i == 9 {
			key = 39
		}
		table[byte(c)] = hidKeyEntry{key, 2}
	}
	keys := [...]byte{45, 46, 47, 48, 49, 51, 52, 53, 54, 55, 56}
	for i, c := range "-=[]\\;'`,./" {
		table[byte(c)] = hidKeyEntry{keys[i], 0}
	}
	for i, c := range "_+{}|:\"~<>?" {
		table[byte(c)] = hidKeyEntry{keys[i], 2}
	}
	table[' '] = hidKeyEntry{44, 0}
	table['\t'] = hidKeyEntry{43, 0}
	table['\n'] = hidKeyEntry{40, 0}
	return table
}()

func encodeASCIIByte(c byte) (hidKeyEntry, bool) {
	if c >= 128 {
		return hidKeyEntry{}, false
	}
	entry := asciiHID[c]
	return entry, entry.key != 0
}

// US keyboard mapping from sender.c encode, including SmileBASIC's inverted
// letter case. CRLF is one Enter; a bare CR is unsupported upstream.
func encodeText(text string) ([][8]byte, error) {
	if text == "" {
		return nil, nil
	}
	reports := make([][8]byte, len(text))
	used, err := encodeInto(reports, text)
	if err != nil {
		return nil, err
	}
	return reports[:used], nil
}

func encodeInto(reports [][8]byte, text string) (int, error) {
	used := 0
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c == '\r' {
			if i+1 < len(text) && text[i+1] == '\n' {
				continue
			}
			return 0, errors.New("text requires printable US ASCII, tabs or line breaks")
		}
		entry, ok := encodeASCIIByte(c)
		if !ok {
			return 0, errors.New("text requires printable US ASCII, tabs or line breaks")
		}
		reports[used] = [8]byte{entry.mods, 0, entry.key}
		used++
	}
	return used, nil
}

type crlfNormalizer struct {
	text string
	pos  int
}

func (n *crlfNormalizer) next() (byte, bool) {
	if n.pos >= len(n.text) {
		return 0, false
	}
	c := n.text[n.pos]
	if c == '\r' && n.pos+1 < len(n.text) && n.text[n.pos+1] == '\n' {
		n.pos += 2
		return '\n', true
	}
	n.pos++
	return c, true
}

func encodeIntoNormalized(reports [][8]byte, text string) (int, error) {
	normalized := crlfNormalizer{text: text}
	used := 0
	for {
		c, ok := normalized.next()
		if !ok {
			return used, nil
		}
		if c == '\r' {
			peek := normalized
			if next, ok := peek.next(); ok && next == '\n' {
				continue
			}
			return 0, errors.New("text requires printable US ASCII, tabs or line breaks")
		}
		entry, ok := encodeASCIIByte(c)
		if !ok {
			return 0, errors.New("text requires printable US ASCII, tabs or line breaks")
		}
		reports[used] = [8]byte{entry.mods, 0, entry.key}
		used++
	}
}
