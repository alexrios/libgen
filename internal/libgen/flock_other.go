//go:build !unix

package libgen

import "os"

func tryLockFile(_ *os.File) error { return nil }
func unlockFile(_ *os.File)        {}
