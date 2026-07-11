package internal

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

//go:embed 7z.exe
var sevenZipExe []byte

//go:embed 7z.dll
var sevenZipDll []byte

func Extract(src, dst string) error {
	ext := strings.ToLower(filepath.Ext(src))

	switch ext {
	case ".zip", ".7z", ".rar":
		return extractWithFull7z(src, dst)
	default:
		return fmt.Errorf("unsupported archive format: %s", ext)
	}
}

func extractWithFull7z(src, dst string) error {
	tmpDir, err := os.MkdirTemp("", "7z-full-extract-*")
	if err != nil {
		return fmt.Errorf("failed to create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	dllPath := filepath.Join(tmpDir, "7z.dll")
	if err := os.WriteFile(dllPath, sevenZipDll, 0644); err != nil {
		return fmt.Errorf("failed to write embedded 7z.dll: %w", err)
	}

	exePath := filepath.Join(tmpDir, "7z.exe")
	if err := os.WriteFile(exePath, sevenZipExe, 0755); err != nil {
		return fmt.Errorf("failed to write embedded 7z.exe: %w", err)
	}

	cmd := exec.Command(exePath, "x", src, "-o"+dst, "-y")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}

	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("7z extraction failed: %v, output: %s", err, string(output))
	}

	return nil
}
