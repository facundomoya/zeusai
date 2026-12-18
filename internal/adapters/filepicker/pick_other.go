//go:build !windows

package filepicker

import "errors"

func pick() ([]string, error) {
	return nil, errors.New("choosing files is not available here yet, type @ and the file path instead")
}
