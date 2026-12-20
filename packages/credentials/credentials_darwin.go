//go:build darwin && !ios

package credentials

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework Security
#import <Foundation/Foundation.h>
#import <Security/Security.h>

// Omit kSecAttrSynchronizable to keep the item in the local login keychain.
static NSMutableDictionary *query(const char *fingerprint) {
    return [NSMutableDictionary dictionaryWithDictionary:@{
        (id)kSecClass: (id)kSecClassGenericPassword,
        (id)kSecAttrService: @"app.densenotes",
        (id)kSecAttrAccount: [NSString stringWithUTF8String:fingerprint],
    }];
}

static OSStatus loadKey(const char *fingerprint, void *key, CFIndex size) {
    @autoreleasepool {
        NSMutableDictionary *q = query(fingerprint);
        [q setObject:@YES forKey:(id)kSecReturnData];
        CFTypeRef data = NULL;
        OSStatus status = SecItemCopyMatching((CFDictionaryRef)q, &data);
        if (status == errSecSuccess) {
            if (data && CFGetTypeID(data) == CFDataGetTypeID() && CFDataGetLength((CFDataRef)data) == size) {
                CFDataGetBytes((CFDataRef)data, CFRangeMake(0, size), key);
            } else {
                status = errSecDecode;
            }
        }
        if (data) CFRelease(data);
        return status;
    }
}

static OSStatus storeKey(const char *fingerprint, void *key, NSUInteger size) {
    @autoreleasepool {
        NSMutableDictionary *q = query(fingerprint);
        NSDictionary *attrs = @{
            (id)kSecAttrLabel: @"Dense Notes",
            (id)kSecValueData: [NSData dataWithBytesNoCopy:key length:size freeWhenDone:NO],
        };
        OSStatus status = SecItemUpdate((CFDictionaryRef)q, (CFDictionaryRef)attrs);
        if (status == errSecItemNotFound) {
            [q addEntriesFromDictionary:attrs];
            status = SecItemAdd((CFDictionaryRef)q, NULL);
        }
        return status;
    }
}

static OSStatus deleteKey(const char *fingerprint) {
    @autoreleasepool {
        return SecItemDelete((CFDictionaryRef)query(fingerprint));
    }
}
*/
import "C"
import "unsafe"

func load(id string) ([]byte, error) {
	name := C.CString(id)
	defer C.free(unsafe.Pointer(name))
	key := make([]byte, keySize)
	switch C.loadKey(name, unsafe.Pointer(&key[0]), keySize) {
	case C.errSecSuccess:
		return key, nil
	case C.errSecItemNotFound:
		return nil, nil
	default:
		return nil, errUnavailable
	}
}

func store(id string, key []byte) error {
	name := C.CString(id)
	defer C.free(unsafe.Pointer(name))
	if C.storeKey(name, unsafe.Pointer(&key[0]), keySize) != C.errSecSuccess {
		return errUnavailable
	}
	return nil
}

func remove(id string) error {
	name := C.CString(id)
	defer C.free(unsafe.Pointer(name))
	status := C.deleteKey(name)
	if status != C.errSecSuccess && status != C.errSecItemNotFound {
		return errUnavailable
	}
	return nil
}
