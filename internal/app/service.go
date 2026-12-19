package app

import "io/fs"

type LayoutStore interface {
	Checked(root, relative string) (fs.FileInfo, error)
	Fingerprint(path string) (string, error)
	Move(root, from, to string) error
	Walk(root string, visit fs.WalkDirFunc) error
}

type RegistrySource struct {
	Read    func(string) ([]byte, error)
	BaseURL string
}

type Service struct {
	OpenGitHub func(repository, ref string) (RegistrySource, error)
	Registry   func(string) ([]byte, error)
	Layouts    LayoutStore
	Locks      RootLocker
	Journals   Journals
	Approvals  Approvals
	Processes  Processes
	LookupEnv  func(string) (string, bool)
	Hooks      GitHooks
	Locations  Locations
	Files      Files
}

type Processes interface {
	OpenShell(Activation) (int, error)
	RunProgram(space Activation, program string, args []string) (int, error)
}

type Approvals interface {
	Approve(root, digest string) error
	Revoke(root string) error
	Approved(root, digest string) (bool, error)
}

type GitHooks interface {
	InstallPreCommit(root string) (changed bool, err error)
	UninstallPreCommit(root string) (changed bool, err error)
}

type Locations interface {
	SpacesHome() (string, error)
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
	Lookup(path string) (fs.FileInfo, error)
	CreateRoot(path string) error
}
