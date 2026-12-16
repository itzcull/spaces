#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
target=${1:?Expected linux-amd64 or linux-arm64}
dist=${2:?Expected package directory}
version=$(bash packaging/version.sh)
package_version=$(printf '%s' "$version" | tr '-' '~')
case "$target" in
  linux-amd64) rpm_arch=x86_64 ;;
  linux-arm64) rpm_arch=aarch64 ;;
  *) exit 2 ;;
esac

# Pass only the package into a disposable container, without a host mount.
for format in deb rpm; do
  case "$format" in
    deb) image=ubuntu:24.04@sha256:168a88cc61bdd95c8f871e3903d4e0a525e340c2b28a70dadd6d1503ecc7c391 ;;
    rpm) image=fedora:43@sha256:f01112b9a1f1d0504ad962d9adfa401425033f8ab067e0a821904ebdde5b8ca5 ;;
  esac
  docker run --platform "linux/${target#linux-}" --rm --network none -i "$image" sh -eu -c '
    cd /tmp
    dd of="spaces.$1" status=none
    case "$1" in
      deb)
        test "$(dpkg-deb -f spaces.deb Architecture)" = "$(dpkg --print-architecture)"
        test "$(dpkg-deb -f spaces.deb Version)" = "$3"
        apt-get -qq install ./spaces.deb ;;
      rpm)
        test "$(rpm -qp --qf "%{BUILDHOST}" spaces.rpm)" = localhost
        test "$(rpm -qp --qf "%{ARCH}" spaces.rpm)" = "$4"
        test "$(rpm -qp --qf "%{VERSION}" spaces.rpm)" = "$3"
        dnf -y --disablerepo="*" install ./spaces.rpm ;;
    esac
    export XDG_STATE_HOME=/tmp/state
    test "$(spaces --version)" = "spaces $2"
    spaces init ./study >/dev/null
    spaces check ./study
    sha256sum study/spaces.json study/.spaces/snapshot.json > before
    case "$1" in
      deb) apt-get -qq remove spaces ;;
      rpm) rpm -e spaces ;;
    esac
    test ! -e /usr/bin/spaces
    sha256sum -c before
  ' test "$format" "$version" "$package_version" "$rpm_arch" < "$dist/spaces-$version-$target.$format"
done
