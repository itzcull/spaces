package main

import (
	"github.com/itzcull/spaces/internal/app"
	"io/fs"
	"time"
)

type Sources interface {
	Available() bool
	Checkouts(root string) app.CheckoutStore
	DefaultBranch(root, url string) (string, error)
	FetchSkill(url, ref, path string) (pin string, files map[string]string, err error)
}

type Service struct {
	Now       func() time.Time
	Sources   Sources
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
	SkillDirectory(root, path string) (fs.FS, error)
	Lookup(string) (fs.FileInfo, error)
	Checked(root, relative string) (fs.FileInfo, error)
	ReadFile(string) ([]byte, error)
	ReadDir(string) ([]fs.DirEntry, error)
	CreateRoot(string) error
	EnsureDir(string) error
	CreateFile(string, []byte) error
	Replace(string, []byte, fs.FileMode) error
}
