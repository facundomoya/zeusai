package core

import (
	"path/filepath"
	"strings"
)

type FileKind int

const (
	FileText FileKind = iota
	FileImage
	FilePDF
)

func KindOf(path string) FileKind {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return FileImage
	case ".pdf":
		return FilePDF
	}
	return FileText
}

type RunOptions struct {
	Edits    bool
	Commands bool
	Files    []string
}
