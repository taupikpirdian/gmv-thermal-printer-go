//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// An installer elevated with another administrator's credentials must not use
// that administrator's AppData, HKCU or Task Scheduler principal. Relaunch the
// same installer with the token/environment of this session's Explorer shell.
func launchAsDesktopUser() (bool, error) {
	current := windows.GetCurrentProcessToken()
	currentUser, err := current.GetTokenUser()
	if err != nil {
		return false, err
	}
	shell := windows.GetShellWindow()
	if shell == 0 {
		return false, fmt.Errorf("desktop pengguna tidak ditemukan; jalankan installer dari desktop Windows pengguna yang akan memakai printer")
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(shell, &pid); err != nil {
		return false, err
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(process)
	var shellToken windows.Token
	if err := windows.OpenProcessToken(process, windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE, &shellToken); err != nil {
		return false, err
	}
	defer shellToken.Close()
	shellUser, err := shellToken.GetTokenUser()
	if err != nil {
		return false, err
	}
	if !current.IsElevated() && currentUser.User.Sid.Equals(shellUser.User.Sid) {
		return false, nil
	}
	if shellToken.IsElevated() {
		return false, fmt.Errorf("desktop Windows berjalan sebagai administrator; gunakan desktop pengguna standar untuk instalasi")
	}
	var primary windows.Token
	if err := windows.DuplicateTokenEx(shellToken, windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE|windows.TOKEN_ASSIGN_PRIMARY, nil, windows.SecurityImpersonation, windows.TokenPrimary, &primary); err != nil {
		return false, err
	}
	defer primary.Close()
	var env *uint16
	if err := windows.CreateEnvironmentBlock(&env, primary, false); err != nil {
		return false, err
	}
	defer windows.DestroyEnvironmentBlock(env)
	exe, err := os.Executable()
	if err != nil {
		return false, err
	}
	app, _ := windows.UTF16PtrFromString(exe)
	command, _ := windows.UTF16PtrFromString(windows.ComposeCommandLine([]string{exe}))
	directory, _ := windows.UTF16PtrFromString(filepath.Dir(exe))
	si := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{})), Desktop: windows.StringToUTF16Ptr(`winsta0\default`)}
	var pi windows.ProcessInformation
	create := windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateProcessWithTokenW")
	ok, _, callErr := create.Call(uintptr(primary), 1, uintptr(unsafe.Pointer(app)), uintptr(unsafe.Pointer(command)), windows.CREATE_UNICODE_ENVIRONMENT, uintptr(unsafe.Pointer(env)), uintptr(unsafe.Pointer(directory)), uintptr(unsafe.Pointer(&si)), uintptr(unsafe.Pointer(&pi)))
	if ok == 0 {
		return false, fmt.Errorf("tidak dapat menjalankan installer sebagai pengguna desktop (%v); buka installer tanpa Run as administrator dari folder yang dapat dibaca pengguna tersebut", callErr)
	}
	windows.CloseHandle(pi.Thread)
	windows.CloseHandle(pi.Process)
	return true, nil
}
