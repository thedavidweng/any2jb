package devtools

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/thedavidweng/any2jb/internal/procgroup"
)

const (
	// stopGrace is how long a child may take to exit after SIGTERM before the
	// whole process group is killed.
	stopGrace = 5 * time.Second
	// maxCapturedOutput caps the stdout kept for the UI, matching mac2jb.
	maxCapturedOutput = 2 << 20
	// maxLineBytes bounds one stdout or stderr line.
	maxLineBytes = 1 << 20
	// stderrTail caps the diagnostics kept for an exit error.
	stderrTail = 4096
)

// supervised owns one child process group and frames its stdout into lines.
// lines is closed after stdout reaches EOF; done is closed after the child is
// reaped. A consumer must drain lines until it closes.
type supervised struct {
	cmd    *exec.Cmd
	lines  chan string
	done   chan struct{}
	stderr *tail
	err    error
}

// startSupervised starts cmd in its own process group and streams its stdout.
func startSupervised(cmd *exec.Cmd) (*supervised, error) {
	if err := procgroup.Configure(cmd); err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		_ = stdout.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = stdout.Close()
		_ = stderr.Close()
		return nil, err
	}
	s := &supervised{
		cmd: cmd, lines: make(chan string, 64), done: make(chan struct{}),
		stderr: &tail{limit: stderrTail},
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		defer close(s.lines)
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 64*1024), maxLineBytes)
		for scanner.Scan() {
			s.lines <- strings.TrimSuffix(scanner.Text(), "\r")
		}
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(s.stderr, stderr)
	}()
	go func() {
		wg.Wait()
		s.err = cmd.Wait()
		close(s.done)
	}()
	return s, nil
}

// Stop ends the child's process group, escalating to SIGKILL after stopGrace.
func (s *supervised) Stop(ctx context.Context) error {
	return procgroup.Stop(ctx, s.cmd, s.done, true, stopGrace, stopGrace)
}

type readySession[T any] struct {
	proc     *supervised
	consumed chan struct{}
	mu       sync.RWMutex
	ready    T
}

type readySessionSpec[T any] struct {
	timeout           time.Duration
	exitedBeforeReady string
	timeoutMessage    string
	parse             func(string) (T, bool)
	classify          func(T) (bool, error)
	onEvent           func(T)
}

func startReadySession[T any](ctx context.Context, cmd *exec.Cmd, spec readySessionSpec[T]) (*readySession[T], error) {
	proc, err := startSupervised(cmd)
	if err != nil {
		return nil, err
	}
	session := &readySession[T]{proc: proc, consumed: make(chan struct{})}
	ready := make(chan T, 1)
	failed := make(chan error, 1)
	go func() {
		defer close(session.consumed)
		for line := range proc.lines {
			event, ok := spec.parse(line)
			if !ok {
				continue
			}
			isReady, failure := spec.classify(event)
			if isReady {
				session.setReady(event)
				select {
				case ready <- event:
				default:
				}
			}
			if failure != nil {
				select {
				case failed <- failure:
				default:
				}
			}
			if spec.onEvent != nil {
				spec.onEvent(event)
			}
		}
	}()
	timeout := time.NewTimer(spec.timeout)
	defer timeout.Stop()
	select {
	case <-ready:
		return session, nil
	case failure := <-failed:
		return nil, session.abort(failure)
	case <-proc.done:
		<-session.consumed
		select {
		case failure := <-failed:
			return nil, session.abort(failure)
		default:
		}
		if proc.err == nil {
			return nil, session.abort(errors.New(spec.exitedBeforeReady))
		}
		return nil, session.abort(proc.exitError())
	case <-ctx.Done():
		return nil, session.abort(ctx.Err())
	case <-timeout.C:
		return nil, session.abort(errors.New(spec.timeoutMessage))
	}
}

func (s *readySession[T]) setReady(event T) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ready = event
}

func (s *readySession[T]) readySnapshot() T {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ready
}

func (s *readySession[T]) Stop(ctx context.Context) error {
	return s.proc.Stop(ctx)
}

func (s *readySession[T]) abort(failure error) error {
	_ = s.proc.Stop(context.Background())
	<-s.consumed
	return failure
}

// runSupervised runs cmd to completion, forwarding stdout lines to onLine and
// stopping the whole group when ctx is done. It returns the captured stdout.
func runSupervised(ctx context.Context, cmd *exec.Cmd, onLine func(string)) (string, error) {
	s, err := startSupervised(cmd)
	if err != nil {
		return "", err
	}
	cancelled := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = s.Stop(context.Background())
		case <-cancelled:
		}
	}()
	var captured strings.Builder
	for line := range s.lines {
		if remaining := maxCapturedOutput - captured.Len(); remaining > 0 {
			write := min(len(line), remaining)
			captured.WriteString(line[:write])
			if write < remaining {
				captured.WriteByte('\n')
			}
		}
		if onLine != nil {
			onLine(line)
		}
	}
	close(cancelled)
	<-s.done
	if ctx.Err() != nil {
		return captured.String(), ctx.Err()
	}
	if s.err != nil {
		return captured.String(), s.exitError()
	}
	return captured.String(), nil
}

// exitError turns a failed exit into a message that names the child and keeps
// the last stderr diagnostics.
func (s *supervised) exitError() error {
	code := -1
	if s.cmd.ProcessState != nil {
		code = s.cmd.ProcessState.ExitCode()
	}
	name := filepath.Base(s.cmd.Path)
	if detail := strings.TrimSpace(s.stderr.String()); detail != "" {
		if index := strings.LastIndexByte(detail, '\n'); index >= 0 {
			detail = detail[index+1:]
		}
		return fmt.Errorf("%s exited with status %d: %s", name, code, detail)
	}
	return fmt.Errorf("%s exited with status %d", name, code)
}

// tail keeps the last limit bytes written to it.
type tail struct {
	mu    sync.Mutex
	buf   []byte
	limit int
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.limit <= 0 {
		t.buf = nil
		return len(p), nil
	}
	if cap(t.buf) < t.limit {
		buf := make([]byte, t.limit)
		copy(buf, t.buf)
		t.buf = buf[:len(t.buf)]
	}
	if len(p) >= t.limit {
		copy(t.buf[:t.limit], p[len(p)-t.limit:])
		t.buf = t.buf[:t.limit]
		return len(p), nil
	}
	if overflow := len(t.buf) + len(p) - t.limit; overflow > 0 {
		copy(t.buf, t.buf[overflow:])
		t.buf = t.buf[:len(t.buf)-overflow]
	}
	copy(t.buf[len(t.buf):len(t.buf)+len(p)], p)
	t.buf = t.buf[:len(t.buf)+len(p)]
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}
