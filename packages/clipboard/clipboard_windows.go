package clipboard

import (
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows CF_HTML is UTF-8 with a header and fragment delimiters.
func HTML() string {
	format, _ := namedFormat("HTML Format")
	return cfHTMLFragment(string(clipboardData(format)))
}

func namedFormat(label string) (uintptr, error) {
	name, _ := windows.UTF16PtrFromString(label)
	format, _, err := windows.NewLazySystemDLL("user32.dll").NewProc("RegisterClipboardFormatW").Call(uintptr(unsafe.Pointer(name)))
	if format == 0 {
		return 0, err
	}
	return format, nil
}

func clipboardData(format uintptr) []byte {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	user := windows.NewLazySystemDLL("user32.dll")
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	ok, _, _ := user.NewProc("OpenClipboard").Call(0)
	if ok == 0 {
		return nil
	}
	defer user.NewProc("CloseClipboard").Call()
	handle, _, _ := user.NewProc("GetClipboardData").Call(format)
	if handle == 0 {
		return nil
	}
	size, _, _ := kernel.NewProc("GlobalSize").Call(handle)
	if size == 0 {
		return nil
	}
	ptr, _, _ := kernel.NewProc("GlobalLock").Call(handle)
	if ptr == 0 {
		return nil
	}
	defer kernel.NewProc("GlobalUnlock").Call(handle)
	// Copy while the HGLOBAL is locked. Keep its address on the Win32 side.
	data := make([]byte, size)
	kernel.NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&data[0])), ptr, size)
	return data
}

func writeHTML(plain, rich string, image []byte) error {
	var bitmap []byte
	if len(image) > 0 {
		var err error
		bitmap, err = dib(image)
		if err != nil {
			return err
		}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	user := windows.NewLazySystemDLL("user32.dll")
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	format, err := namedFormat("HTML Format")
	if err != nil {
		return err
	}

	// EmptyClipboard needs an owner window. This may run off the UI
	// thread, so create a message-only window for this transaction.
	class, _ := windows.UTF16PtrFromString("STATIC")
	const messageWindow = ^uintptr(2)
	owner, _, err := user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, messageWindow, 0, 0, 0)
	if owner == 0 {
		return err
	}
	defer user.NewProc("DestroyWindow").Call(owner)
	if ok, _, err := user.NewProc("OpenClipboard").Call(owner); ok == 0 {
		return err
	}
	defer user.NewProc("CloseClipboard").Call()
	if ok, _, err := user.NewProc("EmptyClipboard").Call(); ok == 0 {
		return err
	}

	// Ownership of a movable HGLOBAL passes to the OS only on success.
	put := func(kind uintptr, data []byte) error {
		const moveable = 2
		size := uintptr(len(data))
		handle, _, err := kernel.NewProc("GlobalAlloc").Call(moveable, size)
		if handle == 0 {
			return err
		}
		ptr, _, err := kernel.NewProc("GlobalLock").Call(handle)
		if ptr == 0 {
			kernel.NewProc("GlobalFree").Call(handle)
			return err
		}
		kernel.NewProc("RtlMoveMemory").Call(ptr, uintptr(unsafe.Pointer(&data[0])), size)
		kernel.NewProc("GlobalUnlock").Call(handle)
		if ok, _, err := user.NewProc("SetClipboardData").Call(kind, handle); ok == 0 {
			kernel.NewProc("GlobalFree").Call(handle)
			return err
		}
		return nil
	}
	if len(image) > 0 {
		// Word and other Office applications can paste CF_DIB even
		// when they ignore the registered PNG or the HTML image.
		const cfDIB = 8
		if err := put(cfDIB, bitmap); err != nil {
			return err
		}
		pngFormat, err := namedFormat("PNG")
		if err != nil {
			return err
		}
		if err := put(pngFormat, image); err != nil {
			return err
		}
	}
	if err := put(format, []byte(cfHTMLDocument(rich))); err != nil {
		return err
	}
	const unicodeText = 13
	text, _ := windows.UTF16FromString(strings.ReplaceAll(strings.ReplaceAll(plain, "\r\n", "\n"), "\n", "\r\n"))
	return put(unicodeText, unsafe.Slice((*byte)(unsafe.Pointer(&text[0])), 2*len(text)))
}
