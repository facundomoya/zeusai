package filepicker

import (
	"errors"
	"os/exec"
)

var dialogs = [][]string{
	{"zenity", "--file-selection", "--multiple", "--separator=\n", "--title=Choose files for Zeus"},
	{"kdialog", "--getopenfilename", ".", "--multiple", "--separate-output", "--title", "Choose files for Zeus"},
}

func pick() ([]string, error) {
	for _, dialog := range dialogs {
		if _, err := exec.LookPath(dialog[0]); err != nil {
			continue
		}
		out, err := exec.Command(dialog[0], dialog[1:]...).Output()
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return lines(string(out)), nil
	}
	return nil, errors.New("choosing files needs zenity or kdialog, type @ and the file path instead")
}
