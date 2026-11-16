package sysinfo

import "testing"

func TestDiskSpace(t *testing.T) {
	d, err := DiskSpace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if d.TotalBytes == 0 || d.FreeBytes > d.TotalBytes {
		t.Fatalf("%+v", d)
	}
}
