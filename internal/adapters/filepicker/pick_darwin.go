package filepicker

import (
	"errors"
	"os/exec"
)

const chooseFiles = `set picked to choose file with prompt "Choose files for Zeus" with multiple selections allowed
set out to ""
repeat with f in picked
	set out to out & POSIX path of f & linefeed
end repeat
return out`

func pick() ([]string, error) {
	out, err := exec.Command("osascript", "-e", chooseFiles).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return lines(string(out)), nil
}
