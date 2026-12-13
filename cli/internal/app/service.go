package app

import (
	"io/fs"
	"time"
)

type Sources interface {
	Available() bool
	Checkouts(root string) CheckoutStore
	DefaultBranch(root, url string) (string, error)
	FetchSkill(url, ref, path string) (pin string, files map[string]string, err error)
}

type LayoutStore interface {
	Checked(root, relative string) (fs.FileInfo, error)
	Fingerprint(path string) (string, error)
	Move(root, from, to string) error
	Walk(root string, visit fs.WalkDirFunc) error
}

type Service struct {
	Layouts   LayoutStore
	Now       func() time.Time
	Sources   Sources
	Locks     RootLocker
	Journals  Journals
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

type ResourceReader interface {
	Checked(root, relative string) (fs.FileInfo, error)
	ReadFile(path string) ([]byte, error)
}

type DocumentReader interface {
	ResourceReader
	ReadDir(path string) ([]fs.DirEntry, error)
}

type ResourceStore interface {
	ResourceReader
	EnsureDir(path string) error
	CreateFile(path string, data []byte) error
	Replace(path string, data []byte, mode fs.FileMode) error
}

type Files interface {
	DocumentReader
	ResourceStore
	SkillDirectory(root, path string) (fs.FS, error)
	Lookup(path string) (fs.FileInfo, error)
	CreateRoot(path string) error
}
