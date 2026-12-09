package cliapp

import (
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

func publishCredentialFile(ctx context.Context, target string, value []byte) (bool, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return false, err
	}
	sid := user.User.Sid
	text := sid.String()
	descriptor, err := windows.SecurityDescriptorFromString("O:" + text + "D:P(A;;FA;;;" + text + ")(A;;FA;;;SY)(A;;FA;;;BA)")
	if err != nil {
		return false, err
	}
	stage := filepath.Join(filepath.Dir(target), ".credential-"+rand.Text())
	path, err := windows.UTF16PtrFromString(stage)
	if err != nil {
		return false, err
	}
	attributes := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: descriptor}
	handle, err := windows.CreateFile(path, windows.GENERIC_WRITE|windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES, 0, &attributes, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return false, err
	}
	file := os.NewFile(uintptr(handle), stage)
	// A filesystem that cannot retain the private descriptor gets no plaintext.
	if err := checkCredentialHandle(handle, descriptor); err != nil {
		return false, errors.Join(err, file.Close(), os.Remove(stage))
	}
	return finishStagedFile(ctx, file, value, func(stage string) (bool, error) {
		return publishGrant(stage, target, false)
	})
}

func checkCredentialHandle(handle windows.Handle, expected *windows.SECURITY_DESCRIPTOR) error {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return err
	}
	if info.FileAttributes&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT) != 0 || info.NumberOfLinks != 1 {
		return fs.ErrPermission
	}
	descriptor, err := windows.GetSecurityInfo(handle, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	if want := expected.String(); want == "" || descriptor.String() != want {
		return fs.ErrPermission
	}
	return nil
}
