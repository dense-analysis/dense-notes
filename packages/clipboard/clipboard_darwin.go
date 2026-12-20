package clipboard

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>

static char *readHTML(void) {
    @autoreleasepool {
        NSString *html = [[NSPasteboard generalPasteboard] stringForType:NSPasteboardTypeHTML];
        return html == nil ? NULL : strdup([html UTF8String]);
    }
}
*/
import "C"
import "unsafe"

func HTML() string {
	p := C.readHTML()
	if p == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p)
}
