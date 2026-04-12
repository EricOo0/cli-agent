package shellsession

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	defaultShellWait      = 1500 * time.Millisecond
	defaultStatusWait     = 1000 * time.Millisecond
	defaultInterruptWait  = 1000 * time.Millisecond
	stuckThreshold        = 5 * time.Second
	maxRecentOutputBytes  = 8192
	maxCommandOutputBytes = 8192
	sentinelPrefix        = "__CLI_AGENT_DONE__:"
	cwdPrefix             = "__CLI_AGENT_CWD__:"
)

func NormalizeShellWait(ms int) time.Duration {
	return normalizeShellWait(ms, defaultShellWait)
}

func normalizeShellWait(ms int, fallback time.Duration) time.Duration {
	if ms <= 0 {
		return fallback
	}
	return time.Duration(ms) * time.Millisecond
}

func newCommandToken() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf[:])
}

func wrapCommand(command string, token string) string {
	return "{ " + command + "; __cli_agent_exit=$?; __cli_agent_cwd=\"$PWD\"; printf '" + sentinelPrefix + token + ":%s\\n' \"$__cli_agent_exit\"; printf '" + cwdPrefix + token + ":%s\\n' \"$__cli_agent_cwd\"; unset __cli_agent_exit __cli_agent_cwd; }\n"
}

func parseSentinelLine(line string, token string) (exitCode string, ok bool) {
	line = strings.TrimSpace(line)
	prefix := sentinelPrefix + token + ":"
	if !strings.HasPrefix(line, prefix) {
		return "", false
	}
	exitCode = strings.TrimSpace(strings.TrimPrefix(line, prefix))
	if exitCode == "" {
		return "", false
	}
	for _, ch := range exitCode {
		if ch < '0' || ch > '9' {
			return "", false
		}
	}
	return exitCode, true
}

func parseCWDLine(line string, token string) (cwd string, ok bool) {
	line = strings.TrimSpace(line)
	prefix := cwdPrefix + token + ":"
	if !strings.HasPrefix(line, prefix) {
		return "", false
	}
	return strings.TrimSpace(strings.TrimPrefix(line, prefix)), true
}

func appendBounded(current string, addition string, maxBytes int) string {
	combined := current + addition
	if len(combined) <= maxBytes {
		return combined
	}
	start := len(combined) - maxBytes
	for start < len(combined) && (combined[start]&0xC0) == 0x80 {
		start++
	}
	if start >= len(combined) {
		start = len(combined) - maxBytes
	}
	return combined[start:]
}

func waitForCondition(ctx context.Context, wait time.Duration, fn func() bool) bool {
	if wait <= 0 {
		return fn()
	}
	deadline := time.Now().Add(wait)
	for {
		if fn() {
			return true
		}
		if time.Now().After(deadline) {
			return fn()
		}
		if ctx != nil {
			select {
			case <-ctx.Done():
				return fn()
			case <-time.After(50 * time.Millisecond):
			}
			continue
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (s *ShellSession) startReader() {
	go func() {
		reader := bufio.NewReader(s.PTY)
		for {
			line, err := reader.ReadString('\n')
			if line != "" {
				s.handleOutputLine(line)
			}
			if err != nil {
				if err == io.EOF {
					s.markBroken("shell pty closed")
					return
				}
				s.markBroken(fmt.Sprintf("shell pty read failed: %v", err))
				return
			}
		}
	}()
}

func (s *ShellSession) handleOutputLine(line string) {
	now := time.Now()

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.current != nil {
		if exitCode, ok := parseSentinelLine(line, s.current.Token); ok {
			s.lastExitCode = exitCode
			return
		}
		if cwd, ok := parseCWDLine(line, s.current.Token); ok {
			s.cwd = cwd
			s.state = ShellStateIdle
			s.current = nil
			s.brokenReason = ""
			return
		}
		s.current.LastOutputAt = now
	}

	s.recentOutput = appendBounded(s.recentOutput, line, maxRecentOutputBytes)
}

func (s *ShellSession) markBroken(reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = ShellStateBroken
	s.brokenReason = reason
}

func (s *ShellSession) initializeShell() error {
	if s.PTY == nil {
		return fmt.Errorf("missing shell pty")
	}
	if _, err := io.WriteString(s.PTY, "stty -echo\n"); err != nil {
		return fmt.Errorf("disable echo: %w", err)
	}
	s.recentOutput = ""
	result := s.Run(context.Background(), "pwd", defaultShellWait)
	if result.Snapshot.Status == ShellStateBroken {
		return fmt.Errorf("initialize shell: %s", result.Snapshot.StatusMessage)
	}
	if strings.TrimSpace(result.Snapshot.Cwd) == "" {
		return fmt.Errorf("initialize shell: failed to capture cwd")
	}
	s.recentOutput = ""
	return nil
}

func (s *ShellSession) Run(ctx context.Context, command string, wait time.Duration) ShellResult {
	wait = normalizeShellWait(int(wait.Milliseconds()), defaultShellWait)

	s.mu.Lock()
	if s.state == ShellStateBroken {
		snapshot := s.Snapshot(time.Now())
		s.mu.Unlock()
		return ShellResult{
			Snapshot: snapshot,
			Output:   "shell session is broken; call shell_reset before running more commands",
		}
	}
	if s.state == ShellStateRunning {
		snapshot := s.Snapshot(time.Now())
		s.mu.Unlock()
		return ShellResult{
			Snapshot: snapshot,
			Output:   "shell is already running a command; use shell_status, shell_interrupt, or shell_reset first",
		}
	}

	token := newCommandToken()
	s.current = &RunningCommand{
		Token:        token,
		Command:      command,
		StartedAt:    time.Now(),
		LastOutputAt: time.Now(),
	}
	s.state = ShellStateRunning
	s.recentOutput = ""
	wrapped := wrapCommand(command, token)
	_, err := io.WriteString(s.PTY, wrapped)
	if err != nil {
		s.state = ShellStateBroken
		s.brokenReason = fmt.Sprintf("shell write failed: %v", err)
		snapshot := s.Snapshot(time.Now())
		s.mu.Unlock()
		return ShellResult{
			Snapshot: snapshot,
			Output:   "shell command could not be written; shell is broken and should be reset",
		}
	}
	s.mu.Unlock()

	waitForCondition(ctx, wait, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.state != ShellStateRunning
	})

	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot := s.Snapshot(time.Now())
	switch s.state {
	case ShellStateRunning:
		return ShellResult{
			Snapshot: snapshot,
			Output:   "command is still running",
		}
	case ShellStateBroken:
		return ShellResult{
			Snapshot: snapshot,
			Output:   "shell command completion could not be determined; call shell_reset",
		}
	default:
		return ShellResult{
			Snapshot: snapshot,
			Output:   strings.TrimSpace(s.recentOutput),
		}
	}
}
