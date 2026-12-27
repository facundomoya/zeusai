package sound

import (
	"syscall"
	"unsafe"
)

const (
	soundAsync     = 0x1
	soundNoDefault = 0x2
	soundMemory    = 0x4
)

var playSound = syscall.NewLazyDLL("winmm.dll").NewProc("PlaySoundW")

func play(wav []byte) {
	if playSound.Find() == nil {
		playSound.Call(uintptr(unsafe.Pointer(&wav[0])), 0, soundAsync|soundNoDefault|soundMemory)
	}
}
