package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// installBinaryTo copies the running binary to targetPath, then removes the source when it
// can. Nothing happens when they are the same file.
func installBinaryTo(sourcePath, targetPath string) error {
	same, err := samePath(sourcePath, targetPath)
	if err != nil || same {
		return err
	}
	absSource, err := filepath.Abs(filepath.Clean(sourcePath))
	if err != nil {
		return fmt.Errorf("resolve source path: %w", err)
	}
	// On Windows the running binary is locked and cannot be renamed/moved.
	// Use copy everywhere for consistency; the source stays in place.
	if err := copyBinary(absSource, targetPath); err != nil {
		return err
	}
	// Try to remove the source after a successful copy; ignore errors
	// (e.g. Windows locks, read-only mounts, same filesystem with hardlinks).
	// absSource is validated inside copyBinary (must be a regular file).
	_ = os.Remove(absSource)
	return nil
}

// copyBinary copies sourcePath to targetPath through a temporary file beside the target, so
// the target is replaced whole or not at all.
func copyBinary(sourcePath, targetPath string) error {
	absSource, err := regularFile(sourcePath)
	if err != nil {
		return err
	}
	// Normalise the destination path too. This constrains the temp file
	// we create inside Dir(targetPath) and the subsequent Rename/Remove
	// to a canonical location.
	absTarget, err := filepath.Abs(filepath.Clean(targetPath))
	if err != nil {
		return fmt.Errorf("resolve target path: %w", err)
	}
	targetDir := filepath.Dir(absTarget)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return err
	}
	tmpName, err := copyToTemp(absSource, targetDir)
	if err != nil {
		return err
	}
	// Set executable permission; no-op on Windows.
	_ = os.Chmod(tmpName, 0o755)
	if err := os.Rename(tmpName, absTarget); err != nil {
		removeTempIn(targetDir, tmpName)
		return err
	}
	return nil
}

// regularFile resolves path to an absolute, cleaned form and checks it is a regular file
// (not a symlink, directory, device, pipe, etc.). The path comes from CLI arguments, so the
// operator has full authority here, but the check short-circuits obvious mistakes (e.g.
// pointing at /dev/zero or a directory) and satisfies static analysis taint tracking.
func regularFile(path string) (string, error) {
	abs, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return "", fmt.Errorf("resolve source path: %w", err)
	}
	fi, err := os.Lstat(abs)
	if err != nil {
		return "", fmt.Errorf("stat source binary: %w", err)
	}
	if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("source binary is not a regular file: %s", abs)
	}
	return abs, nil
}

// copyToTemp copies source into a new temporary file in dir and returns its name. On
// failure the temporary file is removed.
func copyToTemp(source, dir string) (string, error) {
	in, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer in.Close()
	tmpFile, err := os.CreateTemp(dir, ".squelch-bin-*")
	if err != nil {
		return "", err
	}
	tmpName := tmpFile.Name()
	_, err = io.Copy(tmpFile, in)
	if closeErr := tmpFile.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		removeTempIn(dir, tmpName)
		return "", err
	}
	return tmpName, nil
}

// removeTempIn removes name only when it lies inside dir. CreateTemp returns a path we
// constructed, so this is defence-in-depth against any future change and a narrowing
// signal for static taint analysis.
func removeTempIn(dir, name string) {
	if rel, err := filepath.Rel(dir, name); err != nil || strings.HasPrefix(rel, "..") || rel == "." {
		return
	}
	_ = os.Remove(name)
}

func samePath(a, b string) (bool, error) {
	aAbs, err := filepath.Abs(a)
	if err != nil {
		return false, err
	}
	bAbs, err := filepath.Abs(b)
	if err != nil {
		return false, err
	}
	return aAbs == bAbs, nil
}
