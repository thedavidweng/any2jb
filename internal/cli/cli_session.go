package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/thedavidweng/any2jb/internal/app"
	"github.com/thedavidweng/any2jb/internal/session"
	"github.com/thedavidweng/any2jb/locales"
)

func (c *commandLine) status() error {
	s := c.app.Controller.Snapshot()
	if c.json {
		return c.print(s)
	}
	fmt.Fprintln(c.out, app.StageTitle(s.Stage))
	fmt.Fprintf(c.out, "%s: %s\n%s: %s\n", locales.HostProfile(), s.Profile.ID, locales.TransportMode(), s.Transport.Mode)
	for _, check := range s.Checks {
		fmt.Fprintf(c.out, "%s: %s\n%s\n", app.CheckName(check), app.CheckStateTitle(check.State), app.CheckMessage(check, s.Transport.Controller))
		if action := app.CheckNextAction(check); action != "" {
			fmt.Fprintln(c.out, action)
		}
	}
	if s.Stage == session.Indeterminate {
		fmt.Fprintln(c.out, locales.RestartConsole())
		fmt.Fprintln(c.out, cliMessage("cliRestartHint"))
	}
	if app.StartupSecurityApplies(s.Transport) {
		fmt.Fprintln(c.out, locales.StartupSecurityTitle(), locales.StartupSecurityUnverified(), locales.StartupSecurityAction())
	}
	return nil
}

func (c *commandLine) consent(provided, expected, risk string) error {
	c.say(risk)
	if c.terminal {
		c.say(cliMessage("cliPrompt"))
		line, err := c.readLine()
		if err != nil {
			return err
		}
		if strings.EqualFold(strings.TrimSpace(line), "y") {
			return nil
		}
		return cliFail(exitCancelled, cliMessage("cliDeclined"))
	}
	if provided != expected {
		return cliFail(exitCancelled, cliMessage("cliExplicitConsent")+" "+expected)
	}
	return nil
}

func (c *commandLine) operation(s session.Snapshot, err error) error {
	var reject *session.Rejection
	if !errors.As(err, &reject) {
		if err != nil {
			return err
		}
		return c.wait()
	}
	instruction := app.KnownRejectionInstruction(s, reject)
	switch {
	case reject.Stage == session.Indeterminate:
		return cliFail(exitIndeterminate, locales.RecoveryRequired()+"\n"+locales.RestartConsole()+"\n"+cliMessage("cliRestartHint"))
	case instruction != "":
		return cliFail(exitBlocked, instruction)
	case reject.Cause != nil:
		return cliFail(exitBlocked, app.PresentError(reject.Cause))
	case reject.Instruction != "":
		return cliFail(exitBlocked, reject.Instruction)
	}
	return cliFail(exitBlocked, locales.CommandRejected())
}

// prompt reports the console step a live operation waits on: a guided manual
// step or a USB console confirmation, with the identity that acknowledges it.
func (c *commandLine) prompt() (text string, ack func() bool, ok bool) {
	if c.app.Manual != nil {
		if p := c.app.Manual.Prompt(); p.Kind != "" {
			text = app.ManualInstruction(p.Kind)
			if p.Text != "" {
				text += "\n" + p.Text
			}
			return text, func() bool { return c.app.Manual.Acknowledge(p.RunID, p.Sequence) }, true
		}
	}
	if step, id, pending := c.app.USBConfirmation.Current(); pending {
		return app.ConsolePrompt(step), func() bool { return c.app.USBConfirmation.Confirm(id) }, true
	}
	return "", nil, false
}

func (c *commandLine) wait() error {
	for {
		s := c.app.Controller.Snapshot()
		for _, event := range c.app.Controller.Events(c.sequence) {
			c.sequence = event.Sequence
			c.say(fmt.Sprintf("%d %s %d/%d", event.Sequence, app.StageTitle(event.Stage), s.Current, s.Total))
		}
		if text, _, ok := c.prompt(); ok {
			c.say(text)
			c.say(cliMessage("cliAck"))
			return nil
		}
		if s.KeyboardOpen || s.CivSwitchActions.FSHostLive || s.CivSwitchActions.CivHomebrewLive {
			return nil
		}
		if !s.Busy {
			switch s.Stage {
			case session.Indeterminate:
				return cliFail(exitIndeterminate, locales.RecoveryRequired())
			case session.Failed:
				return cliFail(exitError, locales.SessionFailed())
			}
			return nil
		}
		var manual <-chan struct{}
		if c.app.Manual != nil {
			manual = c.app.Manual.Changes()
		}
		select {
		case <-c.app.Controller.Changes():
		case <-manual:
		case <-c.pulse:
		case <-c.signals:
			return c.interrupt()
		}
	}
}

func (c *commandLine) acknowledge(flag string) error {
	text, ack, ok := c.prompt()
	if !ok {
		return cliFail(exitBlocked, locales.CommandRejected())
	}
	c.say(text)
	if err := c.consent(flag, "console-step", locales.ManualAcknowledge()); err != nil {
		return err
	}
	if !ack() {
		return cliFail(exitBlocked, locales.CommandRejected())
	}
	return c.wait()
}
