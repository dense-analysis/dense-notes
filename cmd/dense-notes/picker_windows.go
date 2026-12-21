package main

/*
#cgo LDFLAGS: -lole32 -luuid
#include <stdbool.h>
#define COBJMACROS
#include <windows.h>
#include <shobjidl.h>

// Keep the entire COM apartment on a single thread within this call.
static int openDialog(uintptr_t window, LPCWSTR title, LPCWSTR accept,
                      LPCWSTR filter, LPCWSTR pattern, bool folder, PWSTR *path) {
    HRESULT hr = CoInitializeEx(NULL, COINIT_APARTMENTTHREADED | COINIT_DISABLE_OLE1DDE);
    if (FAILED(hr)) return 0;
    IFileOpenDialog *dialog = NULL;
    hr = CoCreateInstance(&CLSID_FileOpenDialog, NULL, CLSCTX_INPROC_SERVER,
                          &IID_IFileOpenDialog, (void **)&dialog);
    if (SUCCEEDED(hr)) {
        DWORD options;
        hr = IFileOpenDialog_GetOptions(dialog, &options);
        if (SUCCEEDED(hr)) {
            options |= FOS_FORCEFILESYSTEM | FOS_DONTADDTORECENT;
            if (folder) options |= FOS_PICKFOLDERS;
            hr = IFileOpenDialog_SetOptions(dialog, options);
        }
        if (SUCCEEDED(hr) && *filter) {
            COMDLG_FILTERSPEC spec = {filter, pattern};
            hr = IFileOpenDialog_SetFileTypes(dialog, 1, &spec);
        }
        IFileOpenDialog_SetTitle(dialog, title);
        IFileOpenDialog_SetOkButtonLabel(dialog, accept);
        if (SUCCEEDED(hr)) hr = IFileOpenDialog_Show(dialog, (HWND)window);
        IShellItem *item = NULL;
        if (SUCCEEDED(hr)) hr = IFileOpenDialog_GetResult(dialog, &item);
        if (SUCCEEDED(hr)) {
            hr = IShellItem_GetDisplayName(item, SIGDN_FILESYSPATH, path);
            IShellItem_Release(item);
        }
        IFileOpenDialog_Release(dialog);
    }
    CoUninitialize();
    return SUCCEEDED(hr) || hr == HRESULT_FROM_WIN32(ERROR_CANCELLED);
}
*/
import "C"

import (
	"strings"
	"unsafe"

	"fyne.io/fyne/v2/driver"
	"golang.org/x/sys/windows"
)

func (p pathPicker) open(parent any, done func(string, error)) {
	win, _ := parent.(driver.WindowsWindowContext)
	go func() {
		wide := func(s string) *C.WCHAR {
			text, _ := windows.UTF16PtrFromString(s)
			return (*C.WCHAR)(unsafe.Pointer(text))
		}
		pattern := "*" + strings.Join(p.extensions, ";*")
		var path C.PWSTR
		if C.openDialog(C.uintptr_t(win.HWND), wide(p.title), wide(p.accept),
			wide(p.filter), wide(pattern), C.bool(p.folder), &path) == 0 {
			done("", errNoPicker)
			return
		}
		if path == nil {
			done("", nil)
			return
		}
		defer C.CoTaskMemFree(C.LPVOID(unsafe.Pointer(path)))
		done(windows.UTF16PtrToString((*uint16)(unsafe.Pointer(path))), nil)
	}()
}
