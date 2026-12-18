package cli

import (
	"path/filepath"
	"slices"
)

func Dirs(files []string) []string {
	var dirs []string
	for _, f := range files {
		if dir := filepath.Dir(f); !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

func AddDirs(files []string) []string {
	var args []string
	for _, dir := range Dirs(files) {
		args = append(args, "--add-dir", dir)
	}
	return args
}
