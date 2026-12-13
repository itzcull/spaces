package app

import "errors"

var ErrBusy = errors.New("space is busy")

type RootLocker interface {
	Lock(root string) (unlock func() error, err error)
}

type Journals interface {
	Open(root string) (Journal, error)
}

type Journal struct {
	Path      string
	BirthTime string
	Data      []byte
	Save      func(data []byte, empty bool) error
}
