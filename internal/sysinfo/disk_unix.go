//go:build !windows

package sysinfo

import "golang.org/x/sys/unix"

// DiskSpace reports free and total bytes for the volume holding path.
func DiskSpace(path string) (Disk, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return Disk{}, err
	}
	return Disk{FreeBytes: st.Bavail * uint64(st.Bsize), TotalBytes: st.Blocks * uint64(st.Bsize)}, nil
}
