package main

import (
	"github.com/itzcull/spaces/internal/app"
	"io/fs"
)

type Service struct {
	Locks     app.RootLocker
	Journals  app.Journals
	Templates Templates
	Bundles   fs.FS
	Locations Locations
	Files     Files
}

type Locations interface {
	Registry() (path string, data []byte, err error)
	Absolute(string) (string, error)
	Canonical(string) (string, error)
	Stat(string) (fs.FileInfo, error)
	SameFile(fs.FileInfo, fs.FileInfo) bool
}

type Files interface {
	Lookup(string) (fs.FileInfo, error)
	Checked(root, relative string) (fs.FileInfo, error)
	ReadFile(string) ([]byte, error)
	ReadDir(string) ([]fs.DirEntry, error)
	CreateRoot(string) error
	EnsureDir(string) error
	CreateFile(string, []byte) error
	Replace(string, []byte, fs.FileMode) error
}
