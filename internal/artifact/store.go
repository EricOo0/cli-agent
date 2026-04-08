package artifact

import (
	"os"
	"path/filepath"
)

// Store 管理本地导出或大输出文件的存储路径。
type Store struct {
	root string
}

// NewStore 创建 artifact store。
func NewStore(root string) *Store {
	return &Store{root: root}
}

// EnsureDir 确保 artifact 根目录存在，并返回该目录。
func (s *Store) EnsureDir() (string, error) {
	if err := os.MkdirAll(s.root, 0o755); err != nil {
		return "", err
	}
	return filepath.Clean(s.root), nil
}
