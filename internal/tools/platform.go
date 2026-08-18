package tools

import (
	"fmt"
	"runtime"
)

type Platform struct {
	OS   string
	Arch string
}

func DetectPlatform() Platform {
	return Platform{
		OS:   runtime.GOOS,
		Arch: runtime.GOARCH,
	}
}

func (p Platform) String() string {
	return fmt.Sprintf("%s/%s", p.OS, p.Arch)
}

func (p Platform) BinaryExt() string {
	if p.OS == "windows" {
		return ".exe"
	}
	return ""
}

func (p Platform) ArchiveExt() string {
	if p.OS == "windows" {
		return ".zip"
	}
	return ".tar.gz"
}

func (p Platform) Normalized() (string, string) {
	os := p.OS
	arch := p.Arch

	switch os {
	case "darwin":
		os = "darwin"
	case "linux":
		os = "linux"
	case "windows":
		os = "windows"
	}

	switch arch {
	case "amd64", "x86_64":
		arch = "amd64"
	case "arm64", "aarch64":
		arch = "arm64"
	}

	return os, arch
}
