package device

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	hkeyLocalMachine = 0x80000002
	keyRead          = 0x20019
	keyWow64_64Key   = 0x0100
)

var (
	advapi32         = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyEx = advapi32.NewProc("RegOpenKeyExW")
	procRegQueryVal  = advapi32.NewProc("RegQueryValueExW")
	procRegCloseKey  = advapi32.NewProc("RegCloseKey")
)

// GetHostname returns the Windows computer hostname.
func GetHostname() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		return "UNKNOWN_HOST"
	}
	return host
}

// GetMachineGUID reads HKLM\SOFTWARE\Microsoft\Cryptography\MachineGuid (64-bit view).
func GetMachineGUID() string {
	subKey, err := syscall.UTF16PtrFromString(`SOFTWARE\Microsoft\Cryptography`)
	if err != nil {
		return "UNKNOWN_GUID"
	}
	valueName, err := syscall.UTF16PtrFromString("MachineGuid")
	if err != nil {
		return "UNKNOWN_GUID"
	}

	var hKey uintptr
	ret, _, _ := procRegOpenKeyEx.Call(
		uintptr(hkeyLocalMachine),
		uintptr(unsafe.Pointer(subKey)),
		0,
		uintptr(keyRead|keyWow64_64Key),
		uintptr(unsafe.Pointer(&hKey)),
	)
	if ret != 0 {
		return "UNKNOWN_GUID"
	}
	defer procRegCloseKey.Call(hKey)

	var valType uint32
	var bufSize uint32 = 256
	buf := make([]uint16, bufSize/2)

	ret, _, _ = procRegQueryVal.Call(
		hKey,
		uintptr(unsafe.Pointer(valueName)),
		0,
		uintptr(unsafe.Pointer(&valType)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&bufSize)),
	)
	if ret != 0 {
		return "UNKNOWN_GUID"
	}

	guid := syscall.UTF16ToString(buf)
	if guid == "" {
		return "UNKNOWN_GUID"
	}
	return guid
}

// BuildDeviceCode matches Python's build_device_code():
// "{host}|{guid}|{sha256(base)[:12]}"
func BuildDeviceCode() string {
	host := GetHostname()
	guid := GetMachineGUID()
	base := fmt.Sprintf("%s|%s", host, guid)

	sum := sha256.Sum256([]byte(base))
	shortHash := hex.EncodeToString(sum[:])[:12]

	return fmt.Sprintf("%s|%s", base, shortHash)
}
