package lang

import (
	"syscall"
	"unsafe"
)

var userLocaleName = syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultLocaleName")

// system is the user's locale name, such as "it-IT": Windows sets no LANG.
func system() string {
	var name [85]uint16 // LOCALE_NAME_MAX_LENGTH
	n, _, _ := userLocaleName.Call(uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(name[:])
}
