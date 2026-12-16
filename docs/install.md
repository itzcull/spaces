# Install Spaces

Use [Go 1.26 or later](https://go.dev/doc/install) on macOS or Linux.
To install a release or switch versions, see [Install or update Spaces](../README.md#install-or-update-spaces).

## From a checkout

Run this command at the repository root. It installs the current checkout,
including local edits.

```sh
go install .
```

## From the development branch

To try the latest commit on `main` without a local checkout, run:

```sh
go install github.com/itzcull/spaces@main
```

## Verify the installation

[Go installs executables](https://go.dev/ref/mod#go-install) in `GOBIN`.
If you did not set it, Go uses the first `GOPATH` entry's `bin` directory,
usually `$HOME/go/bin`. Add that directory to your `PATH`.

```sh
command -v spaces
spaces --version
```

Check that your shell selects the executable you installed. The CLI reads
the [Go build information](https://pkg.go.dev/runtime/debug#ReadBuildInfo).
It reports `dev` if the build has no module version.

Installing Spaces does not migrate a space. See [upgrade and recovery](lifecycle.md).
