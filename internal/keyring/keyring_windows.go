package keyring

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// osStore reads and writes the Windows Credential Manager entries that
// go-keyring (through danieljoos/wincred) wrote before, so a key saved by an
// earlier version still works, and one saved now still works in it: a
// generic credential named "service:user", with user as its user name and
// the secret's bytes as its blob, kept for the local machine.
type osStore struct{}

var (
	advapi32       = windows.NewLazySystemDLL("advapi32.dll")
	procCredRead   = advapi32.NewProc("CredReadW")
	procCredWrite  = advapi32.NewProc("CredWriteW")
	procCredDelete = advapi32.NewProc("CredDeleteW")
	procCredFree   = advapi32.NewProc("CredFree")
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2
)

// credential is CREDENTIALW.
type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

func (osStore) Get(service, user string) (string, error) {
	target, err := windows.UTF16PtrFromString(service + ":" + user)
	if err != nil {
		return "", err
	}
	var cred *credential
	if ok, _, err := procCredRead.Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&cred))); ok == 0 {
		return "", notFound(err)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(cred))) //nolint:errcheck
	return string(unsafe.Slice(cred.CredentialBlob, cred.CredentialBlobSize)), nil
}

func (osStore) Set(service, user, secret string) error {
	target, err := windows.UTF16PtrFromString(service + ":" + user)
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(user)
	if err != nil {
		return err
	}
	cred := credential{
		Type:               credTypeGeneric,
		TargetName:         target,
		CredentialBlobSize: uint32(len(secret)),
		Persist:            credPersistLocalMachine,
		UserName:           name,
	}
	if secret != "" {
		cred.CredentialBlob = unsafe.StringData(secret)
	}
	if ok, _, err := procCredWrite.Call(uintptr(unsafe.Pointer(&cred)), 0); ok == 0 {
		return err
	}
	return nil
}

func (osStore) Delete(service, user string) error {
	target, err := windows.UTF16PtrFromString(service + ":" + user)
	if err != nil {
		return err
	}
	if ok, _, err := procCredDelete.Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0); ok == 0 {
		return notFound(err)
	}
	return nil
}

func notFound(err error) error {
	if errors.Is(err, windows.ERROR_NOT_FOUND) {
		return ErrNotFound
	}
	return err
}
