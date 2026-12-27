package transport

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/thedavidweng/any2jb/internal/session"
)

// Keyboard owns one supervised helper. FocusLost and Close release neutral and
// wait for teardown; a closed keyboard can never resume without a fresh open.
type Keyboard struct{ p *helperProcess }

func (d *Darwin) OpenKeyboard(ctx context.Context, run session.Run, report session.Report) (*Keyboard, error) {
	return d.openKeyboard(ctx, run, report, "")
}

func (d *Darwin) openKeyboard(ctx context.Context, run session.Run, report session.Report, workspace string) (*Keyboard, error) {
	p, err := d.start(ctx, run, workspace)
	if err != nil {
		return nil, err
	}
	line, err := p.next(ctx)
	if err != nil || line != "MAC2JB_KEYBOARD_READY" {
		return nil, errors.Join(errors.New("USB keyboard did not enumerate"), err, closeWithTimeout(p))
	}
	close(p.owned)
	controller, _ := d.settings()
	d.mu.Lock()
	d.enumerated = controller
	d.mu.Unlock()
	if err := p.audit.event("enumeration_ready", "controller="+controller); err != nil {
		return nil, errors.Join(err, closeWithTimeout(p))
	}
	report(session.Progress{KeyboardController: controller, Processes: []session.Process{{PID: p.cmd.Process.Pid, Name: "keyboard"}}})
	return &Keyboard{p}, nil
}

func (d *Darwin) OpenKeyboardSession(ctx context.Context, run session.Run, report session.Report) (session.Keyboard, error) {
	k, err := d.OpenKeyboard(ctx, run, report)
	if err != nil {
		return nil, err
	}
	return k, nil
}

func (d *Darwin) SelectedKeyboardController() string {
	controller, _ := d.settings()
	return controller
}

func (p *helperProcess) write(ctx context.Context, report [8]byte) error {
	if !session.ValidKeyboardReport(report) {
		return errors.New("invalid packed 8-byte keyboard report")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := p.input.Write(report[:]); err != nil {
		return errors.New("USB keyboard write failed")
	}
	p.inflight = true
	return p.ack(ctx)
}

func (p *helperProcess) ack(ctx context.Context) error {
	line, err := p.next(ctx)
	if err != nil {
		return err
	}
	number, ok := strings.CutPrefix(line, "MAC2JB_KEYBOARD_SENT ")
	if !ok {
		return errors.New("invalid keyboard acknowledgement")
	}
	count, err := strconv.Atoi(number)
	if err != nil || count != p.count+1 || len(number) != decimalDigits(count) {
		return errors.New("invalid keyboard acknowledgement")
	}
	p.inflight = false
	p.count++
	if p.count == 1 || p.count%64 == 0 {
		return p.audit.event("reports_delivered", "count="+strconv.Itoa(p.count))
	}
	return nil
}

func decimalDigits(n int) int {
	digits := 1
	for n >= 10 {
		n /= 10
		digits++
	}
	return digits
}

func (k *Keyboard) Send(ctx context.Context, report [8]byte) error {
	p := k.p
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return errors.New("keyboard is closed")
	}
	err := p.write(ctx, report)
	p.mu.Unlock()
	if err != nil {
		return errors.Join(err, closeWithTimeout(p))
	}
	return nil
}
func (k *Keyboard) FocusLost(ctx context.Context) error { return k.Close(ctx) }
func (k *Keyboard) Close(ctx context.Context) error     { return k.p.close(ctx) }
