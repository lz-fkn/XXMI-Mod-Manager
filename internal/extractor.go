package internal

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/bodgit/sevenzip"
	"github.com/nwaples/rardecode/v2"
)

func Extract(src, dst string) error {
	ext := strings.ToLower(filepath.Ext(src))

	switch ext {
	case ".zip":
		return extractZip(src, dst)

	case ".rar":
		return extractRAR(src, dst)

	case ".7z":
		return extract7z(src, dst)

	default:
		return fmt.Errorf("unsupported archive format: %s", ext)
	}
}

func extractZip(src, dst string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		path := filepath.Join(dst, f.Name)

		if !strings.HasPrefix(
			filepath.Clean(path),
			filepath.Clean(dst)+string(os.PathSeparator),
		) {
			return fmt.Errorf("zip slip: %s", f.Name)
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(path, 0755); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}

		rc, err := f.Open()
		if err != nil {
			return err
		}

		out, err := os.Create(path)
		if err != nil {
			rc.Close()
			return err
		}

		_, copyErr := io.Copy(out, rc)

		out.Close()
		rc.Close()

		if copyErr != nil {
			return copyErr
		}
	}

	return nil
}

func extractRAR(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()

	r, err := rardecode.NewReader(f)
	if err != nil {
		return err
	}

	for {
		h, err := r.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}

		path := filepath.Join(dst, h.Name)

		if h.IsDir {
			if err := os.MkdirAll(path, 0755); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}

		out, err := os.Create(path)
		if err != nil {
			return err
		}

		_, copyErr := io.Copy(out, r)
		out.Close()

		if copyErr != nil {
			return copyErr
		}
	}
}

func extract7z(src, dst string) error {
	r, err := sevenzip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		path := filepath.Join(dst, f.Name)

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(path, 0755); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}

		rc, err := f.Open()
		if err != nil {
			return err
		}

		out, err := os.Create(path)
		if err != nil {
			rc.Close()
			return err
		}

		_, copyErr := io.Copy(out, rc)

		out.Close()
		rc.Close()

		if copyErr != nil {
			return copyErr
		}
	}

	return nil
}
