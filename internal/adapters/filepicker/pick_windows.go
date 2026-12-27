package filepicker

import (
	"fmt"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	noChangeDir      = 0x8
	allowMultiSelect = 0x200
	fileMustExist    = 0x1000
	explorer         = 0x80000
)

var (
	dialogs         = syscall.NewLazyDLL("comdlg32.dll")
	getOpenFileName = dialogs.NewProc("GetOpenFileNameW")
	dialogError     = dialogs.NewProc("CommDlgExtendedError")
)

type openFileName struct {
	structSize      uint32
	owner           uintptr
	instance        uintptr
	filter          *uint16
	customFilter    *uint16
	maxCustomFilter uint32
	filterIndex     uint32
	file            *uint16
	maxFile         uint32
	fileTitle       *uint16
	maxFileTitle    uint32
	initialDir      *uint16
	title           *uint16
	flags           uint32
	fileOffset      uint16
	fileExtension   uint16
	defaultExt      *uint16
	customData      uintptr
	hook            uintptr
	templateName    *uint16
	reserved        uintptr
	reserved2       uint32
	flagsEx         uint32
}

func pick() ([]string, error) {
	buffer := make([]uint16, 32768)
	filter := utf16.Encode([]rune("All files\x00*.*\x00Images\x00*.png;*.jpg;*.jpeg;*.gif;*.webp\x00PDF\x00*.pdf\x00\x00"))
	title := utf16.Encode([]rune("Choose files for Zeus\x00"))
	dialog := openFileName{
		filter:  &filter[0],
		file:    &buffer[0],
		maxFile: uint32(len(buffer)),
		title:   &title[0],
		flags:   explorer | allowMultiSelect | fileMustExist | noChangeDir,
	}
	dialog.structSize = uint32(unsafe.Sizeof(dialog))
	if ok, _, _ := getOpenFileName.Call(uintptr(unsafe.Pointer(&dialog))); ok == 0 {
		if code, _, _ := dialogError.Call(); code != 0 {
			return nil, fmt.Errorf("open the file picker: error %d", code)
		}
		return nil, nil
	}
	return split(buffer), nil
}
