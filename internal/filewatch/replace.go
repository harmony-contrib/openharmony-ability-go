package filewatch

import (
	"os"
	"syscall"
)

// ReplaceFile replaces target with replacement, preserving target's permissions
// and ownership when target already exists.
func ReplaceFile(target, replacement string) error {
	if info, err := os.Stat(target); err == nil {
		if err := os.Chmod(replacement, info.Mode().Perm()|info.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky)); err != nil {
			return err
		}
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			_ = os.Lchown(replacement, int(st.Uid), int(st.Gid))
		}
	}
	return os.Rename(replacement, target)
}
