package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/thedavidweng/any2jb/internal/app"
)

type cliLine struct {
	text string
	err  error
}

// interrupt maps Ctrl-C onto the controller's own semantics: Cancel before
// anything reached the console, Stop after. Without a running operation it
// only ends this command line; a verified session is left to Finish.
func (c *commandLine) interrupt() error {
	s := c.app.Controller.Snapshot()
	if !s.Busy {
		return cliFail(exitCancelled, cliMessage("cliDeclined"))
	}
	var err error
	if s.SideEffects {
		_, err = c.app.Controller.Stop()
	} else {
		_, err = c.app.Controller.Cancel()
	}
	if err != nil {
		return &cliFailure{exitBlocked, err}
	}
	if err := c.wait(); err != nil {
		return err
	}
	return cliFail(exitCancelled, cliMessage("cliDeclined"))
}

func (c *commandLine) startInput() {
	if c.lines != nil {
		return
	}
	c.lines = make(chan cliLine)
	go func() {
		defer close(c.lines)
		scanner := bufio.NewScanner(c.in)
		scanner.Buffer(make([]byte, 4096), 1<<20)
		for scanner.Scan() {
			c.lines <- cliLine{text: scanner.Text()}
		}
		if err := scanner.Err(); err != nil {
			c.lines <- cliLine{err: err}
		}
	}()
}

func (c *commandLine) readLine() (string, error) {
	c.startInput()
	select {
	case line, ok := <-c.lines:
		if !ok {
			return "", io.EOF
		}
		return line.text, line.err
	case <-c.signals:
		return "", c.interrupt()
	}
}

func (c *commandLine) runShell() (err error) {
	c.shell = true
	defer func() {
		c.shell = false
		// EOF and a failed script never abandon a live writer/host.
		if c.app.Controller.Snapshot().Busy {
			cleanup := c.interrupt()
			if err == nil {
				err = cleanup
			}
		}
	}()
	for {
		if c.terminal {
			fmt.Fprint(c.stderr, "any2jb> ")
		}
		line, readErr := c.readLine()
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return readErr
		}
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		args, parseErr := cliArguments(line)
		if parseErr != nil {
			return parseErr
		}
		if len(args) == 1 && args[0] == "exit" {
			return nil
		}
		if err := c.execute(args); err != nil {
			if !c.terminal {
				return err
			}
			c.say(app.PresentError(err))
		}
	}
}

// Scripts accept whitespace-separated arguments, quotes and backslash escapes,
// or a JSON argv array for lossless paths. There is no expansion or shell execution.
func cliArguments(line string) ([]string, error) {
	if strings.HasPrefix(strings.TrimSpace(line), "[") {
		var args []string
		err := json.Unmarshal([]byte(line), &args)
		return args, err
	}
	var args []string
	var word strings.Builder
	var quote rune
	escaped, started := false, false
	for _, r := range line {
		if escaped {
			word.WriteRune(r)
			escaped = false
			started = true
			continue
		}
		if r == '\\' && quote != '\'' {
			escaped = true
			started = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
			continue
		}
		switch r {
		case '\'', '"':
			quote, started = r, true
		case ' ', '\t':
			if started {
				args = append(args, word.String())
				word.Reset()
				started = false
			}
		default:
			word.WriteRune(r)
			started = true
		}
	}
	if quote != 0 || escaped {
		return nil, errors.New(cliMessage("cliInvalidArguments"))
	}
	if started {
		args = append(args, word.String())
	}
	return args, nil
}
