//go:build darwin || linux

package sound

import (
	"fmt"
	"hash/crc32"
	"os"
	"os/exec"
	"path/filepath"
)

func file(wav []byte) string {
	path := filepath.Join(os.TempDir(), fmt.Sprintf("zeus-%08x.wav", crc32.ChecksumIEEE(wav)))
	if _, err := os.Stat(path); err == nil {
		return path
	}
	if os.WriteFile(path, wav, 0o644) != nil {
		return ""
	}
	return path
}

func start(name string, args ...string) {
	cmd := exec.Command(name, args...)
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}
