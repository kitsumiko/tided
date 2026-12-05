//go:build windows

package store

import "errors"

func LockModule(project, name string) (func(), error) {
	return nil, errors.New("news refresh locking is not yet supported on Windows")
}
