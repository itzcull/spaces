# Install Spaces

Choose one installation method. The private builds need no Go toolchain at
runtime.

| Host (`uname -sm`) | Target | Package manager |
| --- | --- | --- |
| Darwin arm64 | `darwin-arm64` | Homebrew |
| Linux x86_64 | `linux-amd64` | APT or DNF |
| Linux aarch64 | `linux-arm64` | APT or DNF |

For Nix, use `nix profile install .#default` from a trusted checkout.
For a host registry, use the [Home Manager instructions](../README.md#provision-with-home-manager).

## Get a private build

Use a [local build](#build-packages) or a successful private
[verification run](https://github.com/itzcull/spaces/actions/workflows/verify.yml)
on main that includes distribution artifacts. Confirm the commit before
downloading. Each artifact contains packages for **one** target.
These are review builds, not signed releases or automatic update feeds.

For example, with an authenticated [GitHub CLI](https://cli.github.com/manual/gh_run_download),
replace RUN_ID with the approved run number. Choose your target.
Download to a new directory.

```sh
target=darwin-arm64
gh run download RUN_ID --repo itzcull/spaces --name "spaces-$target" --dir "spaces-$target"
cd "spaces-$target"
```

From the package directory, run `shasum -a 256 -c SHA256SUMS` on macOS or
`sha256sum -c SHA256SUMS` on Linux. Stop if a check fails. Checksums detect
damage. They do not authenticate the publisher. Do not mix builds.

## macOS: Homebrew

A tap is a directory of Homebrew package definitions. Create a local tap
once. This keeps the archive private. Homebrew reads it next to the
formula (`spaces.rb`) without a download token.

```sh
HOMEBREW_DEVELOPER=1 brew tap-new --no-git itzcull/spaces-local
```

If this tap already exists, check that it is your dedicated Spaces tap
before copying files. Review the formula before installing it.

```sh
cp spaces.rb spaces-*-darwin-arm64.tar.gz "$(brew --repo itzcull/spaces-local)/Formula/"
brew install itzcull/spaces-local/spaces
```

For a newer version, verify the new build and repeat the copy. Run
`brew upgrade itzcull/spaces-local/spaces`. To remove the executable, run
`brew uninstall itzcull/spaces-local/spaces`. The local tap retains the archives.

## Linux: APT or DNF

Use the command for your distribution. The `./` selects the local package.

```sh
# Debian or Ubuntu
sudo apt install ./spaces-*.deb

# Fedora or another RPM distribution with DNF
sudo dnf install ./spaces-*.rpm
```

Repeat the appropriate command with a verified newer version to upgrade.
To uninstall, use `sudo apt remove spaces` or `sudo dnf remove spaces`.
Linux package versions use `~` before a prerelease suffix instead of `-`.

## Portable executable

On any supported host, extract the archive in the verified package
directory. Use a directory without an existing `spaces` file.

```sh
tar -xzf spaces-*.tar.gz
./spaces --version
```

Run it directly or put it in a directory on your PATH. To remove it,
delete only the executable you installed.

## Check the installation

Run `command -v spaces` and `spaces --version` to confirm the selected
installation. Changing the package does not migrate a space. Before an
upgrade, preserve the prior executable, checkout and matching private state.
See [upgrade and recovery](lifecycle.md).

## Build packages

From the repository root, use Bash, Git, Go 1.26 or later, tar, gzip and
shasum. Linux packaging downloads a pinned [nFPM](https://nfpm.goreleaser.com/)
build tool into a temporary directory.

[Package builds](../packaging/build.sh) use the [Git version](../packaging/version.sh).
Use a clean checkout with full history and tags. Run `bash packaging/version.sh`
to preview the version. A clean tag such as `v1.0.0` produces `1.0.0`.
Later commits produce development builds with a commit count and hash.
Without a matching tag, the version starts with `0.0.0-dev`.

Plain `go build` and the default Nix package report `dev`.
To build a single executable with the package version, run:

```sh
version=$(bash packaging/version.sh) &&
  (cd cli && go build -ldflags="-X main.cliVersion=$version" -o ../spaces .)
```

Use a new output directory for each target. The build refuses to replace one.

```sh
mkdir -p dist
for target in darwin-arm64 linux-amd64 linux-arm64; do
  bash packaging/build.sh "$target" "dist/$target" || break
  bash tests/distribution.sh "$target" "dist/$target" || break
done
```

The archive test uses Ruby to check the Homebrew formula. It runs the
executable only on a matching host. To test Linux packages with Docker,
run `bash tests/install-linux.sh linux-arm64 dist/linux-arm64` or substitute
`linux-amd64` in both arguments. Cross-architecture execution needs emulation.

[CI](../.github/workflows/verify.yml) checks each target on a matching runner.
It retains private main build artifacts for 14 days. It does not tag or publish releases.
