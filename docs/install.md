# Install Spaces

Use [Go 1.26 or later](https://go.dev/doc/install) on macOS or Linux.
You need Git access to the private repository to download Spaces.

## From a checkout

Run this command at the repository root. It installs the current checkout,
including local edits.

```sh
go install .
```

## From GitHub

Configure [private module access](https://go.dev/ref/mod#private-modules)
for `github.com/itzcull/spaces`. To install the development branch without
changing your Go settings, run:

```sh
GOPRIVATE=github.com/itzcull/spaces go install github.com/itzcull/spaces@main
```

Once a release includes the [root Go module](../go.mod), use
`@latest` instead of `@main` for the latest release. To install a specific
release, use its Git tag instead.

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
