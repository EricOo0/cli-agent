package shellsession

import (
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type RunningCommand struct {
	Token        string
	Command      string
	StartedAt    time.Time
	LastOutputAt time.Time
}

type ShellSession struct {
	ID            string
	ChatSessionID string
	Cmd           *exec.Cmd
	PTY           *os.File
	Workspace     string
	BaseEnv       []string

	mu           sync.Mutex
	cwd          string
	state        ShellState
	current      *RunningCommand
	lastExitCode string
	recentOutput string
	brokenReason string
}

func (s *ShellSession) Snapshot(now time.Time) ShellSnapshot {
	if s == nil {
		return NoSessionSnapshot()
	}

	snapshot := ShellSnapshot{
		Status:         s.state,
		Exists:         true,
		SessionShellID: s.ID,
		Cwd:            s.cwd,
		LastExitCode:   s.lastExitCode,
		RecentOutput:   s.recentOutput,
		StatusMessage:  s.brokenReason,
	}

	if s.current != nil {
		snapshot.CurrentCommand = s.current.Command
		if !s.current.StartedAt.IsZero() {
			snapshot.ElapsedMS = now.Sub(s.current.StartedAt).Milliseconds()
		}
		if !s.current.LastOutputAt.IsZero() {
			snapshot.IdleMS = now.Sub(s.current.LastOutputAt).Milliseconds()
		}
	}

	return snapshot
}

func pickShellCommand() (name string, args []string) {
	if _, err := exec.LookPath("bash"); err == nil {
		return "bash", []string{"--noprofile", "--norc"}
	}
	return "sh", nil
}

func sanitizeBaseEnv(base []string) []string {
	filtered := make([]string, 0, len(base)+3)
	for _, entry := range base {
		switch {
		case strings.HasPrefix(entry, "PS1="):
			continue
		case strings.HasPrefix(entry, "PROMPT_COMMAND="):
			continue
		case strings.HasPrefix(entry, "BASH_SILENCE_DEPRECATION_WARNING="):
			continue
		default:
			filtered = append(filtered, entry)
		}
	}
	filtered = append(filtered, "PS1=")
	filtered = append(filtered, "PROMPT_COMMAND=")
	filtered = append(filtered, "BASH_SILENCE_DEPRECATION_WARNING=1")
	return filtered
}
