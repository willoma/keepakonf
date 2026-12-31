package fsops

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// Owner is what a write chowns to — a nil uid or gid keeps the writer's
// corresponding id.
type Owner struct {
	UID *uint32
	GID *uint32
}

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
// replaced by the real file. Owner chowns the placed file and any
// directories this write creates — never pre-existing ones. No backups.
func ApplyTarget(target string, content []byte, mode *fs.FileMode, owner *Owner) error {
	name := filepath.Base(target)
	if name == "." || name == string(filepath.Separator) {
		return fmt.Errorf("%q %w", target, errNoFileName)
	}

	parent := filepath.Dir(target)
	if err := ensureParent(parent, owner); err != nil {
		return err
	}

	tmp := filepath.Join(parent, fmt.Sprintf(".%s.keepakonf-%d", name, os.Getpid()))
	if err := writeAtomic(tmp, target, content, mode, owner); err != nil {
		//nolint:errcheck // best-effort cleanup of the temp file
		_ = os.Remove(tmp)

		return err
	}

	return nil
}

// ensureParent creates missing directories up to parent, failing when a
// path component exists but is not a directory. Directories this write
// creates are chowned to owner; pre-existing directories never are.
func ensureParent(parent string, owner *Owner) error {
	missing, err := missingParents(parent)
	if err != nil {
		return err
	}

	for _, dir := range slices.Backward(missing) {
		//nolint:gosec // G301: missing parents are created 0755 as specified
		if err := os.Mkdir(dir, 0o755); err != nil {
			return fmt.Errorf("cannot create %q: %w", dir, err)
		}

		if err := chown(dir, owner); err != nil {
			return err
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
func writeAtomic(tmp, target string, content []byte, declared *fs.FileMode, owner *Owner) error {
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
	if writeErr == nil {
		writeErr = chown(tmp, owner)
	}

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

// chown changes path's owner, leaving either side unchanged when nil. A
// nil owner — or one with both sides nil — leaves path untouched.
func chown(path string, owner *Owner) error {
	if owner == nil || (owner.UID == nil && owner.GID == nil) {
		return nil
	}

	uid, gid := -1, -1
	if owner.UID != nil {
		uid = int(*owner.UID)
	}

	if owner.GID != nil {
		gid = int(*owner.GID)
	}

	if err := os.Chown(path, uid, gid); err != nil {
		return fmt.Errorf("cannot chown %q: %w", path, err)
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
