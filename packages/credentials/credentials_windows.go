package credentials

import (
	"bytes"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2 // Same user and machine across logon sessions.
)

// CREDENTIALW from wincred.h. A generic credential holds opaque binary data.
type credential struct {
	Flags, Type             uint32
	TargetName, Comment     *uint16
	LastWritten             windows.Filetime
	BlobSize                uint32
	Blob                    *byte
	Persist, AttributeCount uint32
	Attributes              unsafe.Pointer
	TargetAlias, UserName   *uint16
}

var advapi = windows.NewLazySystemDLL("advapi32.dll")

func target(id string) *uint16 {
	// Both the prefix and the validated fingerprint are ASCII without NULs.
	name, _ := windows.UTF16PtrFromString("app.densenotes/" + id)
	return name
}

func load(id string) ([]byte, error) {
	var item *credential
	ok, _, err := advapi.NewProc("CredReadW").Call(
		uintptr(unsafe.Pointer(target(id))), credTypeGeneric, 0, uintptr(unsafe.Pointer(&item)))
	if ok == 0 {
		if err == windows.ERROR_NOT_FOUND {
			return nil, nil
		}
		return nil, errUnavailable
	}
	defer advapi.NewProc("CredFree").Call(uintptr(unsafe.Pointer(item)))
	if item.BlobSize != keySize || item.Blob == nil {
		return nil, errInvalid
	}
	data := unsafe.Slice(item.Blob, keySize)
	defer clear(data)
	return bytes.Clone(data), nil
}

func store(id string, key []byte) error {
	item := credential{
		Type: credTypeGeneric, TargetName: target(id),
		BlobSize: keySize, Blob: &key[0], Persist: credPersistLocalMachine,
	}
	ok, _, _ := advapi.NewProc("CredWriteW").Call(uintptr(unsafe.Pointer(&item)), 0)
	if ok == 0 {
		return errUnavailable
	}
	return nil
}

func remove(id string) error {
	ok, _, err := advapi.NewProc("CredDeleteW").Call(uintptr(unsafe.Pointer(target(id))), credTypeGeneric, 0)
	if ok == 0 && err != windows.ERROR_NOT_FOUND {
		return errUnavailable
	}
	return nil
}
