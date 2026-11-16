//go:build windows

package sysinfo

import "golang.org/x/sys/windows"

// DiskSpace reports free and total bytes for the volume holding path.
func DiskSpace(path string) (Disk, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return Disk{}, err
	}
	var free, total, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(p, &free, &total, &totalFree); err != nil {
		return Disk{}, err
	}
	return Disk{FreeBytes: free, TotalBytes: total}, nil
}
