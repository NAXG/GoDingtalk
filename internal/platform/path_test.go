package platform

import "testing"

func TestPathHelpers(t *testing.T) {
	if got := convertWindowsPathToWSL(`C:\Users\demo\file.txt`); got != "/mnt/c/Users/demo/file.txt" {
		t.Fatalf("convertWindowsPathToWSL() = %q", got)
	}
	if got := convertWSLPathToWindows("/mnt/d/work/file.txt"); got != `D:\work\file.txt` {
		t.Fatalf("convertWSLPathToWindows() = %q", got)
	}
	if !isWSLPath("/mnt/e/data/cookies.json") {
		t.Fatal("isWSLPath() = false, want true")
	}
	if isWSLPath("/tmp/cookies.json") {
		t.Fatal("isWSLPath() = true, want false")
	}
	if got := NormalizeForTarget(`E:\data\cookies.json`, "linux", true); got != "/mnt/e/data/cookies.json" {
		t.Fatalf("NormalizeForTarget() = %q", got)
	}
	if got := NormalizeForTarget("/mnt/d/work/file.txt", "windows", false); got != `D:\work\file.txt` {
		t.Fatalf("NormalizeForTarget() = %q", got)
	}
	if got := NormalizeForTarget("/tmp/file.txt", "linux", false); got != "/tmp/file.txt" {
		t.Fatalf("NormalizeForTarget() unexpectedly rewrote %q", got)
	}
}
