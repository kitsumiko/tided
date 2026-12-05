package upkeep

import "errors"

func (w *workspace) lock() (func(), error) {
	return nil, errors.New("reference upkeep currently requires macOS or Linux")
}
