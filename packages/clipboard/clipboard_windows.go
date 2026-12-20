package clipboard

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows CF_HTML is UTF-8 with a header and fragment delimiters.
func HTML() string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	user := windows.NewLazySystemDLL("user32.dll")
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	name, _ := windows.UTF16PtrFromString("HTML Format")
	format, _, _ := user.NewProc("RegisterClipboardFormatW").Call(uintptr(unsafe.Pointer(name)))
	ok, _, _ := user.NewProc("OpenClipboard").Call(0)
	if ok == 0 {
		return ""
	}
	defer user.NewProc("CloseClipboard").Call()
	handle, _, _ := user.NewProc("GetClipboardData").Call(format)
	if handle == 0 {
		return ""
	}
	size, _, _ := kernel.NewProc("GlobalSize").Call(handle)
	if size == 0 {
		return ""
	}
	ptr, _, _ := kernel.NewProc("GlobalLock").Call(handle)
	if ptr == 0 {
		return ""
	}
	defer kernel.NewProc("GlobalUnlock").Call(handle)
	// Copy while the HGLOBAL is locked. Keep its address on the Win32 side.
	data := make([]byte, size)
	kernel.NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&data[0])), ptr, size)
	return cfHTMLFragment(string(data))
}
