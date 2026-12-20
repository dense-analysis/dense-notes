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

static int offerHTML(const char *plain, const char *rich, const void *image, size_t size) {
    @autoreleasepool {
        NSPasteboard *board = [NSPasteboard generalPasteboard];
        NSPasteboardItem *item = [[[NSPasteboardItem alloc] init] autorelease];
        if (size && ![item setData:[NSData dataWithBytes:image length:size]
                          forType:NSPasteboardTypePNG]) {
            return 0;
        }
        if (![item setString:[NSString stringWithUTF8String:plain]
                     forType:NSPasteboardTypeString] ||
            ![item setString:[NSString stringWithUTF8String:rich]
                     forType:NSPasteboardTypeHTML]) {
            return 0;
        }
        [board clearContents];
        return [board writeObjects:@[item]];
    }
}
*/
import "C"
import (
	"errors"
	"unsafe"
)

func HTML() string {
	p := C.readHTML()
	if p == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p)
}

func writeHTML(plain, rich string, image []byte) error {
	p, h := C.CString(plain), C.CString(rich)
	defer C.free(unsafe.Pointer(p))
	defer C.free(unsafe.Pointer(h))
	if C.offerHTML(p, h, unsafe.Pointer(unsafe.SliceData(image)), C.size_t(len(image))) == 0 {
		return errors.New("could not write to the pasteboard")
	}
	return nil
}
