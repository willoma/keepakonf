package fsops

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// Static apply-target errors.
var (
	errNoFileName   = errors.New("has no file name")
	errNotDirectory = errors.New("is not a directory")
	errNoParent     = errors.New("parent does not exist")
)

// ApplyTarget atomically writes content to target: a temp file in the
// target directory, then rename. Missing parent directories are created
// 0755 & ~umask; a new file lands 0644 & ~umask; an existing file keeps
// its mode; a declared mode is applied exactly; a symlink at target is
// replaced by the real file. No backups.
func ApplyTarget(target string, content []byte, mode *fs.FileMode) error {
	name := filepath.Base(target)
	if name == "." || name == string(filepath.Separator) {
		return fmt.Errorf("%q %w", target, errNoFileName)
	}

	parent := filepath.Dir(target)
	if err := ensureParent(parent); err != nil {
		return err
	}

	tmp := filepath.Join(parent, fmt.Sprintf(".%s.keepakonf-%d", name, os.Getpid()))
	if err := writeAtomic(tmp, target, content, mode); err != nil {
		//nolint:errcheck // best-effort cleanup of the temp file
		_ = os.Remove(tmp)

		return err
	}

	return nil
}

// ensureParent creates missing directories up to parent, failing when a
// path component exists but is not a directory.
func ensureParent(parent string) error {
	missing, err := missingParents(parent)
	if err != nil {
		return err
	}

	for _, dir := range slices.Backward(missing) {
		//nolint:gosec // G301: missing parents are created 0755 as specified
		if err := os.Mkdir(dir, 0o755); err != nil {
			return fmt.Errorf("cannot create %q: %w", dir, err)
		}
	}

	return nil
}

// missingParents lists the directories from parent up to the first
// existing ancestor, failing when a component exists but isn't a dir.
func missingParents(parent string) ([]string, error) {
	var missing []string

	dir := parent
	for {
		info, err := os.Stat(dir)
		if err == nil {
			if !info.IsDir() {
				return nil, fmt.Errorf("%q %w", dir, errNotDirectory)
			}

			return missing, nil
		}

		if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("cannot stat %q: %w", dir, err)
		}

		missing = append(missing, dir)

		up := filepath.Dir(dir)
		if up == dir {
			return nil, fmt.Errorf("cannot create %q: %w", dir, errNoParent)
		}

		dir = up
	}
}

// writeAtomic writes content into the temp file tmp and renames it onto
// target. A declared mode applies exactly; otherwise an existing regular
// file keeps its mode and a new file lands 0644 & ~umask.
func writeAtomic(tmp, target string, content []byte, declared *fs.FileMode) error {
	mode, exact := existingMode(target)
	if declared != nil {
		mode, exact = *declared, true
	}

	if !exact {
		mode = 0o644
	}

	//nolint:gosec // G304: target is the managed path being applied
	file, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("cannot write %q: %w", target, err)
	}

	writeErr := writeAndSync(file, content, mode, exact)

	if err := file.Close(); writeErr == nil {
		writeErr = err
	}

	if writeErr != nil {
		return fmt.Errorf("cannot write %q: %w", target, writeErr)
	}

	if err := os.Rename(tmp, target); err != nil {
		return fmt.Errorf("cannot write %q: %w", target, err)
	}

	return nil
}

// writeAndSync writes content, syncs it, and chmods it exactly when
// exact — a new file keeps the umask-masked 0644.
func writeAndSync(file *os.File, content []byte, mode fs.FileMode, exact bool) error {
	if _, err := file.Write(content); err != nil {
		//nolint:wrapcheck // caller adds the target context
		return err
	}

	if err := file.Sync(); err != nil {
		//nolint:wrapcheck // caller adds the target context
		return err
	}

	if exact {
		if err := file.Chmod(mode); err != nil {
			//nolint:wrapcheck // caller adds the target context
			return err
		}
	}

	return nil
}

// existingMode returns the mode of a regular file at target, when one
// exists — a symlink doesn't keep its mode.
func existingMode(target string) (fs.FileMode, bool) {
	info, err := os.Lstat(target)
	if err != nil || !info.Mode().IsRegular() {
		return 0, false
	}

	return info.Mode().Perm(), true
}
