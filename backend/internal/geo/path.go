package geo

import (
	"os"
	"path/filepath"
)

// ResolvePath locates a relative file path across multiple directory depths.
func ResolvePath(path string) string {
	candidates := []string{
		path,
		filepath.Join("..", path),
		filepath.Join("../..", path),
		filepath.Join("../../..", path),
	}
	for _, cand := range candidates {
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	return path
}
