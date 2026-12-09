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
	case ".zip", ".7z", ".rar", ".mmp":
		return run7z(func(exePath string) error {
			cmd := exec.Command(exePath, "x", src, "-o"+dst, "-y")
			hideWindow(cmd)
			if output, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("7z extraction failed: %v, output: %s", err, string(output))
			}
			return nil
		})
	default:
		return fmt.Errorf("unsupported archive format: %s", ext)
	}
}

func Compress(srcDir, destPath string) error {
	srcDir, err := filepath.Abs(srcDir)
	if err != nil {
		return err
	}
	destPath, err = filepath.Abs(destPath)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return err
	}

	return run7z(func(exePath string) error {
		cmd := exec.Command(exePath, "a", "-t7z", "-mx=5", destPath, "*")
		cmd.Dir = srcDir
		hideWindow(cmd)
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("7z compression failed: %v, output: %s", err, string(output))
		}
		return nil
	})
}

func ExtractFile(src, name string) ([]byte, error) {
	var result []byte

	err := run7z(func(exePath string) error {
		cmd := exec.Command(exePath, "e", "-so", src, name)
		hideWindow(cmd)

		output, err := cmd.Output()
		if err != nil {
			return fmt.Errorf("7z could not read %s: %v", name, err)
		}
		result = output
		return nil
	})

	return result, err
}

func run7z(fn func(exePath string) error) error {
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

	return fn(exePath)
}

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
}
