package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/bytedance/cli-agent/internal/artifact"
)

// ExportService 负责将 inspect 视图导出到本地 JSON。
type ExportService struct {
	inspect *InspectService
	store   *artifact.Store
}

// NewExportService 创建导出服务。
func NewExportService(inspect *InspectService, store *artifact.Store) *ExportService {
	return &ExportService{
		inspect: inspect,
		store:   store,
	}
}

// ExportSessionJSON 将某个 session 的 inspect 视图导出到 JSON 文件。
func (s *ExportService) ExportSessionJSON(ctx context.Context, sessionID string, limit int) (string, error) {
	dir, err := s.store.EnsureDir()
	if err != nil {
		return "", err
	}

	view, err := s.inspect.LoadSessionView(ctx, sessionID, limit)
	if err != nil {
		return "", err
	}

	path := filepath.Join(dir, fmt.Sprintf("session-%s-%s.json", sessionID, time.Now().UTC().Format("20060102T150405Z")))
	data, err := json.MarshalIndent(view, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}

	return path, nil
}
