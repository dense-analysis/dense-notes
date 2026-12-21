//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit -framework UniformTypeIdentifiers
#include <stdbool.h>
#import <AppKit/AppKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>

extern void densePickerResult(uintptr_t token, char *path);

static void openPanel(uintptr_t window, uintptr_t token, const char *title,
                      const char *accept, const char *extensions, bool folder, bool ssh) {
    @autoreleasepool {
        NSOpenPanel *panel = [NSOpenPanel openPanel];
        panel.message = [NSString stringWithUTF8String:title];
        panel.prompt = [NSString stringWithUTF8String:accept];
        panel.canChooseDirectories = folder;
        panel.canChooseFiles = !folder;
        panel.canCreateDirectories = folder;
        if (ssh) {
            panel.showsHiddenFiles = YES;
            panel.directoryURL = [NSURL fileURLWithPath:[NSHomeDirectory() stringByAppendingPathComponent:@".ssh"]];
        }
        if (*extensions) {
            NSMutableArray *types = [NSMutableArray array];
            for (NSString *ext in [[NSString stringWithUTF8String:extensions] componentsSeparatedByString:@"."]) {
                if (!ext.length) continue;
                UTType *type = [UTType typeWithFilenameExtension:ext];
                if (type) [types addObject:type];
            }
            panel.allowedContentTypes = types;
        }
        [panel beginSheetModalForWindow:(NSWindow *)window completionHandler:^(NSModalResponse response) {
            const char *path = response == NSModalResponseOK ? panel.URL.fileSystemRepresentation : NULL;
            densePickerResult(token, (char *)path);
        }];
    }
}
*/
import "C"

import (
	"runtime/cgo"
	"strings"
	"unsafe"

	"fyne.io/fyne/v2/driver"
)

// RunNative is called on Fyne's UI thread. Present a sheet and return
// immediately so AppKit receives events through the normal window loop.
func (p pathPicker) open(parent any, done func(string, error)) {
	mac, ok := parent.(driver.MacWindowContext)
	if !ok || mac.NSWindow == 0 {
		done("", errNoPicker)
		return
	}
	title, accept := C.CString(p.title), C.CString(p.accept)
	extensions := C.CString(strings.Join(p.extensions, ""))
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(accept))
	defer C.free(unsafe.Pointer(extensions))
	C.openPanel(C.uintptr_t(mac.NSWindow), C.uintptr_t(cgo.NewHandle(done)),
		title, accept, extensions, C.bool(p.folder), C.bool(p.ssh))
}

//export densePickerResult
func densePickerResult(token C.uintptr_t, path *C.char) {
	h := cgo.Handle(token)
	defer h.Delete()
	h.Value().(func(string, error))(C.GoString(path), nil)
}
