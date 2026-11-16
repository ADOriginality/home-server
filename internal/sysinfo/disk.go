// Package sysinfo reports facts about the drive DriveFlix runs from.
package sysinfo

// Disk is the space on the volume holding a path.
type Disk struct {
	FreeBytes  uint64 `json:"free_bytes"`
	TotalBytes uint64 `json:"total_bytes"`
}

// LowSpaceBytes is the free space below which the admin is warned.
const LowSpaceBytes = 5 << 30
