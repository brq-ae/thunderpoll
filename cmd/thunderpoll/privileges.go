package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

const appUser = 65532

// dropPrivileges hands the data folder to an ordinary user and then becomes that
// user. Docker creates a missing bind-mounted folder as root, so starting as an
// ordinary user would make the first install fail with "permission denied".
func dropPrivileges(dataDir string) error {
	if os.Geteuid() != 0 {
		return nil
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	err := filepath.WalkDir(dataDir, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Lchown(path, appUser, appUser)
	})
	if err != nil {
		return fmt.Errorf("preparing the data folder: %w", err)
	}
	if err := syscall.Setgroups(nil); err != nil {
		return err
	}
	if err := syscall.Setgid(appUser); err != nil {
		return err
	}
	return syscall.Setuid(appUser)
}
