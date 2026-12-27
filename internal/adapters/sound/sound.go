package sound

import _ "embed"

var (
	//go:embed click.wav
	click []byte
	//go:embed confirm.wav
	confirm []byte
)

type Player struct{}

func (Player) Click() { play(click) }

func (Player) Confirm() { play(confirm) }
