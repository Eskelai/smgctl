package app

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// Never unlink the lock inode: other processes may already have it open. Kernel releases locks on exit.
func fileLock(p string) (func(), error) {
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return nil, e
	}
	f, e := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		return nil, fmt.Errorf("another operation holds lock: %w", e)
	}
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
}
func (m Manager) lock() (func(), error) { return fileLock(filepath.Join(m.Dir, "mutation.lock")) }
