package clipboard

import (
	"fmt"

	"github.com/atotto/clipboard"

	"zeusai/internal/ports"
)

var _ ports.Clipboard = Clipboard{}

type Clipboard struct{}

func (Clipboard) Copy(text string) error {
	if err := clipboard.WriteAll(text); err != nil {
		return fmt.Errorf("copy to the clipboard: %w", err)
	}
	return nil
}
