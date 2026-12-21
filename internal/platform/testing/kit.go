package testing

import (
	"os"
	"path/filepath"
)

// moduleRoot finds the directory with go.mod. A test runs in its package's
// directory, somewhere below it.
func moduleRoot() string {
	dir, _ := os.Getwd()
	for dir != filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		dir = filepath.Dir(dir)
	}
	return dir
}
