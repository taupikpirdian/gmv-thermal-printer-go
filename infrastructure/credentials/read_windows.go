// Package credentials reads existing OS-managed MQTT credentials; it does not provision them.
package credentials

import (
	"errors"
	"golang.org/x/sys/windows"
	"unicode/utf16"
	"unsafe"
)

type credential struct {
	Flags, Type             uint32
	TargetName, Comment     *uint16
	LastWritten             windows.Filetime
	BlobSize                uint32
	Blob                    *byte
	Persist, AttributeCount uint32
	Attributes              uintptr
	TargetAlias, Username   *uint16
}

// Read reads a Generic Credential with a UTF-16 password from Windows Credential Manager.
func Read(target string) (string, string, error) {
	name, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return "", "", errors.New("invalid Windows credential target")
	}
	dll := windows.NewLazySystemDLL("advapi32.dll")
	var c *credential
	ok, _, _ := dll.NewProc("CredReadW").Call(uintptr(unsafe.Pointer(name)), 1, 0, uintptr(unsafe.Pointer(&c)))
	if ok == 0 {
		return "", "", errors.New("cannot read MQTT credential from Windows Credential Manager")
	}
	defer dll.NewProc("CredFree").Call(uintptr(unsafe.Pointer(c)))
	if c == nil || c.BlobSize > 5120 || c.BlobSize%2 != 0 {
		return "", "", errors.New("invalid Windows MQTT credential format")
	}
	var pass string
	if c.BlobSize > 0 {
		if c.Blob == nil {
			return "", "", errors.New("missing Windows MQTT credential blob")
		}
		pass = string(utf16.Decode(unsafe.Slice((*uint16)(unsafe.Pointer(c.Blob)), int(c.BlobSize/2))))
	}
	return windows.UTF16PtrToString(c.Username), pass, nil
}
