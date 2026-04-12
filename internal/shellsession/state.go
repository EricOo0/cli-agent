package shellsession

type ShellState string

const (
	ShellStateNoSession ShellState = "no_session"
	ShellStateIdle      ShellState = "idle"
	ShellStateRunning   ShellState = "running"
	ShellStateBroken    ShellState = "broken"
)

type ShellSnapshot struct {
	Status         ShellState `json:"status"`
	Exists         bool       `json:"exists"`
	SessionShellID string     `json:"session_shell_id"`
	Cwd            string     `json:"cwd"`
	CurrentCommand string     `json:"current_command"`
	ElapsedMS      int64      `json:"elapsed_ms"`
	IdleMS         int64      `json:"idle_ms"`
	LastExitCode   string     `json:"last_exit_code"`
	RecentOutput   string     `json:"recent_output"`
	StatusMessage  string     `json:"status_message"`
}

type ShellResult struct {
	Snapshot      ShellSnapshot `json:"snapshot"`
	Output        string        `json:"output"`
	CleanupStatus string        `json:"cleanup_status,omitempty"`
}

func NoSessionSnapshot() ShellSnapshot {
	return ShellSnapshot{
		Status:        ShellStateNoSession,
		Exists:        false,
		StatusMessage: "no shell session exists for this chat session",
	}
}

type sentinelResult struct {
	ExitCode string
	Cwd      string
}
