package workspace

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

func (l Local) SkillDirectory(root, path string) (fs.FS, error) {
	info, err := l.Checked(root, path)
	if err != nil || info == nil || !info.IsDir() {
		return nil, fmt.Errorf("invalid local skill directory: %s", path)
	}
	return os.DirFS(filepath.Join(root, path)), nil
}
