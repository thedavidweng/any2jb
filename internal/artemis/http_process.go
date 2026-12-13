package artemis

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/thedavidweng/any2jb/internal/procgroup"
)

// maxToolOutput bounds what the pinned tool may print; the largest legitimate
// reply is one backup manifest.
const maxToolOutput = 4 << 20

// freshBackupFolder allocates a new 0700 backup folder under support, outside
// every run and export workspace.
func (c Client) freshBackupFolder(prefix string) (string, error) {
	if c.Support == "" {
		return "", errors.New("no private support directory for Artemis backups")
	}
	parent := filepath.Join(c.Support, "artemis", "backups")
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", err
	}
	return os.MkdirTemp(parent, prefix+"-")
}

// privateFile writes body into a new 0600 file the pinned tool reads, and
// returns its path with the cleanup that removes it.
func (c Client) privateFile(prefix string, body []byte) (string, func(), error) {
	parent := filepath.Join(c.Support, "artemis")
	if c.Support == "" {
		parent = ""
	} else if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp(parent, prefix+"-")
	if err != nil {
		return "", nil, err
	}
	file := filepath.Join(dir, prefix+".lua")
	cleanup := func() { _ = os.RemoveAll(dir) }
	if err := os.WriteFile(file, body, 0o600); err != nil {
		cleanup()
		return "", nil, err
	}
	return file, cleanup, nil
}

// hostArgs validates the console address and returns the tool's endpoint flags.
func (c Client) hostArgs(host string) ([]string, error) {
	if err := ConsoleAddress(host, c.AllowLoopback); err != nil {
		return nil, err
	}
	return append([]string{"--host", host}, c.portArgs()...), nil
}

func (c Client) portArgs() []string {
	if c.Port == 0 || c.Port == DefaultPort {
		return nil
	}
	return []string{"--port", strconv.Itoa(c.Port)}
}

// script resolves and verifies the pinned tool before it may run.
func (c Client) script() (string, error) {
	root, err := PluginRoot(c.ToolRoot, c.Manifest, SaveKitPlugin)
	if err != nil {
		return "", err
	}
	if _, err := readRecorded(root, c.Manifest, SaveKitPlugin, httpTool); err != nil {
		return "", err
	}
	return filepath.Join(root, filepath.FromSlash(httpTool)), nil
}

func (c Client) run(ctx context.Context, args ...string) ([]byte, error) {
	script, err := c.script()
	if err != nil {
		return nil, err
	}
	if c.Node == "" {
		return nil, errors.New("no verified Node binary for the Artemis HTTP tool")
	}
	cmd := exec.CommandContext(ctx, string(c.Node), append([]string{script}, args...)...)
	if err := procgroup.Configure(cmd); err != nil {
		return nil, err
	}
	stdout, stderr := &bounded{limit: maxToolOutput}, &bounded{limit: 64 << 10}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	if err := cmd.Wait(); err != nil {
		_ = procgroup.Signal(cmd, true)
		if stopped := ctx.Err(); stopped != nil {
			return nil, fmt.Errorf("the Artemis HTTP tool was stopped: %w", stopped)
		}
		if stdout.err != nil || stderr.err != nil {
			return nil, errors.Join(stdout.err, stderr.err)
		}
		return nil, toolError(cmd, err, stderr.buf.String())
	}
	if stdout.err != nil {
		return nil, stdout.err
	}
	return stdout.buf.Bytes(), nil
}

var failedLine = regexp.MustCompile(`FAILED(?:\[([A-Z]+)\])?: (.*)`)

// toolError keeps the pinned tool's failure code and bounded message. A raw
// Node stack is truncated: it is diagnostics, never something to show whole.
func toolError(cmd *exec.Cmd, wait error, stderr string) error {
	failure := &ToolError{Exit: -1, Message: strings.TrimSpace(stderr)}
	if cmd.ProcessState != nil {
		failure.Exit = cmd.ProcessState.ExitCode()
	}
	for line := range strings.Lines(stderr) {
		line = strings.TrimSuffix(line, "\n")
		if match := failedLine.FindStringSubmatch(strings.TrimRight(line, "\r")); match != nil {
			failure.Kind, failure.Message = match[1], match[2]
		}
	}
	if failure.Message == "" {
		failure.Message = wait.Error()
	}
	if len(failure.Message) > 512 {
		failure.Message = failure.Message[:512]
	}
	return failure
}

func decode(output []byte, target any) error {
	trimmed := bytes.TrimSpace(output)
	if len(trimmed) == 0 {
		return fmt.Errorf("%w: the Artemis HTTP tool printed nothing", ErrProtocol)
	}
	if err := json.Unmarshal(trimmed, target); err != nil {
		return fmt.Errorf("%w: %v", ErrProtocol, err)
	}
	return nil
}

// bounded captures child output up to a limit and fails the run beyond it.
type bounded struct {
	buf   bytes.Buffer
	limit int
	err   error
}

func (b *bounded) Write(p []byte) (int, error) {
	if b.err != nil {
		return 0, b.err
	}
	if b.buf.Len()+len(p) > b.limit {
		b.err = fmt.Errorf("the Artemis HTTP tool printed more than %d bytes", b.limit)
		return 0, b.err
	}
	return b.buf.Write(p)
}
