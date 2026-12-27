package engine

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"zeusai/internal/core"
	"zeusai/internal/ports"
)

var attachment = regexp.MustCompile(`(?:^|\s)@(?:"([^"]+)"|(\S+))`)

func (e *Engine) Job(request string) (*Job, error) {
	var files []string
	for _, m := range attachment.FindAllStringSubmatch(request, -1) {
		path := cmp.Or(m[1], m[2])
		if !filepath.IsAbs(path) {
			path = filepath.Join(e.dir, path)
		}
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			return nil, fmt.Errorf("could not find the file %s", path)
		}
		files = append(files, path)
	}
	job := NewJob(strings.TrimSpace(attachment.ReplaceAllString(request, " ")))
	if job.Request == "" {
		return nil, errors.New("write what to do with the files too")
	}
	job.Files = files
	return job, nil
}

func reads(runner ports.Runner, files []string) bool {
	reader, ok := runner.(ports.FileReader)
	for _, f := range files {
		if kind := core.KindOf(f); kind != core.FileText && (!ok || !reader.Reads(kind)) {
			return false
		}
	}
	return true
}
