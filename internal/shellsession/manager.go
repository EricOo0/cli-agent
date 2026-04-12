package shellsession

import (
	"fmt"
	"os/exec"
	"sync"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

type Manager struct {
	workspaceRoot string
	baseEnv       []string

	mu       sync.Mutex
	sessions map[string]*ShellSession
}

func NewManager(workspaceRoot string, baseEnv []string) *Manager {
	return &Manager{
		workspaceRoot: workspaceRoot,
		baseEnv:       append([]string(nil), baseEnv...),
		sessions:      make(map[string]*ShellSession),
	}
}

func (m *Manager) GetOrCreate(chatSessionID string) (*ShellSession, error) {
	m.mu.Lock()
	if session, ok := m.sessions[chatSessionID]; ok {
		m.mu.Unlock()
		return session, nil
	}
	m.mu.Unlock()

	name, args := pickShellCommand()
	cmd := exec.Command(name, args...)
	cmd.Dir = m.workspaceRoot
	cmd.Env = sanitizeBaseEnv(m.baseEnv)

	ptmx, err := pty.Start(cmd)
	if err != nil {
		return nil, fmt.Errorf("start pty shell: %w", err)
	}

	session := &ShellSession{
		ID:            chatSessionID,
		ChatSessionID: chatSessionID,
		Cmd:           cmd,
		PTY:           ptmx,
		Workspace:     m.workspaceRoot,
		BaseEnv:       sanitizeBaseEnv(m.baseEnv),
		cwd:           m.workspaceRoot,
		state:         ShellStateIdle,
	}
	session.startReader()
	if err := session.initializeShell(); err != nil {
		_ = teardownSession(session)
		return nil, err
	}
	m.mu.Lock()
	m.sessions[chatSessionID] = session
	m.mu.Unlock()
	return session, nil
}

func (m *Manager) Status(chatSessionID string, wait time.Duration) ShellSnapshot {
	m.mu.Lock()
	session, ok := m.sessions[chatSessionID]
	m.mu.Unlock()
	if !ok {
		return NoSessionSnapshot()
	}
	wait = normalizeShellWait(int(wait.Milliseconds()), defaultStatusWait)
	if wait > 0 {
		time.Sleep(wait)
	}
	return session.Snapshot(time.Now())
}

func (m *Manager) Run(chatSessionID string, command string, wait time.Duration) ShellResult {
	session, err := m.GetOrCreate(chatSessionID)
	if err != nil {
		snapshot := NoSessionSnapshot()
		snapshot.Status = ShellStateBroken
		snapshot.Exists = false
		snapshot.StatusMessage = err.Error()
		return ShellResult{
			Snapshot: snapshot,
			Output:   "failed to create shell session",
		}
	}
	return session.Run(nil, command, wait)
}

func (m *Manager) Interrupt(chatSessionID string) ShellResult {
	m.mu.Lock()
	session, ok := m.sessions[chatSessionID]
	m.mu.Unlock()
	if !ok {
		return ShellResult{
			Snapshot: NoSessionSnapshot(),
			Output:   "no running command",
		}
	}

	session.mu.Lock()
	running := session.state == ShellStateRunning && session.Cmd != nil && session.Cmd.Process != nil
	pid := 0
	if session.Cmd != nil && session.Cmd.Process != nil {
		pid = session.Cmd.Process.Pid
	}
	session.mu.Unlock()

	if !running || pid == 0 {
		return ShellResult{
			Snapshot: session.Snapshot(time.Now()),
			Output:   "no running command",
		}
	}

	if session.PTY != nil {
		if _, err := session.PTY.Write([]byte{3}); err == nil {
			waitForCondition(nil, defaultInterruptWait, func() bool {
				session.mu.Lock()
				defer session.mu.Unlock()
				return session.state != ShellStateRunning
			})
		}
	}

	session.mu.Lock()
	stillRunning := session.state == ShellStateRunning
	session.mu.Unlock()
	if stillRunning {
		if err := unix.Kill(-pid, unix.SIGINT); err != nil {
			session.markBroken(fmt.Sprintf("interrupt failed: %v", err))
			return ShellResult{
				Snapshot: session.Snapshot(time.Now()),
				Output:   "interrupt failed; call shell_reset",
			}
		}
	}

	waitForCondition(nil, defaultInterruptWait, func() bool {
		session.mu.Lock()
		defer session.mu.Unlock()
		return session.state != ShellStateRunning
	})

	snapshot := session.Snapshot(time.Now())
	if snapshot.Status == ShellStateRunning {
		return ShellResult{
			Snapshot: snapshot,
			Output:   "interrupt did not complete; use shell_status or shell_reset",
		}
	}
	if snapshot.Status == ShellStateBroken {
		return ShellResult{
			Snapshot: snapshot,
			Output:   "interrupt left shell broken; call shell_reset",
		}
	}
	return ShellResult{
		Snapshot: snapshot,
		Output:   "shell interrupt sent",
	}
}

func (m *Manager) Reset(chatSessionID string) ShellResult {
	m.mu.Lock()
	cleanupStatus := ""
	if session, ok := m.sessions[chatSessionID]; ok {
		if status := teardownSession(session); status != "" {
			cleanupStatus = status
		}
		delete(m.sessions, chatSessionID)
	}
	m.mu.Unlock()

	session, err := m.GetOrCreate(chatSessionID)
	if err != nil {
		snapshot := NoSessionSnapshot()
		snapshot.Status = ShellStateBroken
		snapshot.StatusMessage = err.Error()
		return ShellResult{
			Snapshot:      snapshot,
			Output:        "shell reset failed",
			CleanupStatus: cleanupStatus,
		}
	}
	return ShellResult{
		Snapshot:      session.Snapshot(time.Now()),
		Output:        "shell session reset",
		CleanupStatus: cleanupStatus,
	}
}

func (m *Manager) Close(chatSessionID string) error {
	m.mu.Lock()
	session, ok := m.sessions[chatSessionID]
	if !ok {
		m.mu.Unlock()
		return nil
	}
	delete(m.sessions, chatSessionID)
	m.mu.Unlock()
	_ = teardownSession(session)
	return nil
}

func (m *Manager) CloseAll() error {
	m.mu.Lock()
	sessions := make(map[string]*ShellSession, len(m.sessions))
	for id, session := range m.sessions {
		sessions[id] = session
	}
	m.sessions = make(map[string]*ShellSession)
	m.mu.Unlock()
	for _, session := range sessions {
		_ = teardownSession(session)
	}
	return nil
}

func teardownSession(session *ShellSession) string {
	if session == nil || session.Cmd == nil || session.Cmd.Process == nil {
		return ""
	}

	pid := session.Cmd.Process.Pid
	cleanupStatus := ""
	if err := unix.Kill(-pid, unix.SIGKILL); err != nil && err != unix.ESRCH {
		cleanupStatus = fmt.Sprintf("partial cleanup: %v", err)
	}
	if session.PTY != nil {
		_ = session.PTY.Close()
	}
	_, _ = session.Cmd.Process.Wait()
	return cleanupStatus
}
