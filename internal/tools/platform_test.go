package tools

import (
	"testing"
)

func TestDetectPlatform(t *testing.T) {
	p := DetectPlatform()
	if p.OS == "" {
		t.Error("expected OS to be set")
	}
	if p.Arch == "" {
		t.Error("expected Arch to be set")
	}
}

func TestPlatform_BinaryExt(t *testing.T) {
	p := Platform{OS: "linux", Arch: "amd64"}
	if p.BinaryExt() != "" {
		t.Errorf("expected empty ext for linux, got %q", p.BinaryExt())
	}

	p = Platform{OS: "windows", Arch: "amd64"}
	if p.BinaryExt() != ".exe" {
		t.Errorf("expected .exe for windows, got %q", p.BinaryExt())
	}
}

func TestPlatform_Normalized(t *testing.T) {
	tests := []struct {
		input    Platform
		wantOS   string
		wantArch string
	}{
		{Platform{"linux", "amd64"}, "linux", "amd64"},
		{Platform{"darwin", "arm64"}, "darwin", "arm64"},
		{Platform{"windows", "x86_64"}, "windows", "amd64"},
		{Platform{"linux", "aarch64"}, "linux", "arm64"},
	}

	for _, tt := range tests {
		gotOS, gotArch := tt.input.Normalized()
		if gotOS != tt.wantOS || gotArch != tt.wantArch {
			t.Errorf("%v.Normalized() = (%s, %s), want (%s, %s)",
				tt.input, gotOS, gotArch, tt.wantOS, tt.wantArch)
		}
	}
}
