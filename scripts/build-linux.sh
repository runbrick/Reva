#!/bin/sh
set -eu

if [ "$(uname -s)" != "Linux" ]; then
    echo "Run build-linux.sh on Linux; use build.sh on macOS and build.ps1 on Windows." >&2
    exit 1
fi

cd "$(dirname "$0")/.."
arch=${1:-$(go env GOHOSTARCH)}
case "$arch" in
    amd64)
        deb_arch="amd64"
        rpm_arch="x86_64"
        ;;
    arm64)
        deb_arch="arm64"
        rpm_arch="aarch64"
        ;;
    *)
        echo "Architecture must be amd64 or arm64." >&2
        exit 1
        ;;
esac

version=$(sed -n 's/^version[[:space:]]*=[[:space:]]*"\([^"]*\)".*/\1/p' viva.toml | head -n 1)
if [ -z "$version" ]; then
    echo "Missing version in viva.toml" >&2
    exit 1
fi

output_dir="dist/linux-$arch"
mkdir -p "$output_dir"

# Build GUI app and headless CLIs
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -ldflags="-s -w" -o "$output_dir/reva" ./cmd/reva
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -ldflags="-s -w" -o "$output_dir/reva-run" ./cmd/reva-run
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -ldflags="-s -w" -o "$output_dir/reva-load" ./cmd/reva-load

# 1. Tarball archive
tar_stage="$output_dir/reva-$version-linux-$arch"
rm -rf "$tar_stage"
mkdir -p "$tar_stage"
cp "$output_dir/reva" "$output_dir/reva-run" "$output_dir/reva-load" "$tar_stage/"
cp assets/icon.png "$tar_stage/reva.png"
tar -C "$output_dir" -czf "$output_dir/reva-$version-linux-$arch.tar.gz" "reva-$version-linux-$arch"
rm -rf "$tar_stage"

# 2. Debian (.deb) package
deb_root="$output_dir/deb-stage"
rm -rf "$deb_root"
mkdir -p "$deb_root/DEBIAN" \
         "$deb_root/usr/bin" \
         "$deb_root/usr/share/applications" \
         "$deb_root/usr/share/icons/hicolor/256x256/apps"

install -m 0755 "$output_dir/reva" "$deb_root/usr/bin/reva"
install -m 0755 "$output_dir/reva-run" "$deb_root/usr/bin/reva-run"
install -m 0755 "$output_dir/reva-load" "$deb_root/usr/bin/reva-load"
install -m 0644 assets/icon.png "$deb_root/usr/share/icons/hicolor/256x256/apps/reva.png"

cat > "$deb_root/usr/share/applications/reva.desktop" <<'EOF'
[Desktop Entry]
Name=Reva
Comment=Local API client and load testing workbench
Exec=/usr/bin/reva
Icon=reva
Terminal=false
Type=Application
Categories=Development;Network;
EOF

cat > "$deb_root/DEBIAN/control" <<EOF
Package: reva
Version: $version
Section: devel
Priority: optional
Architecture: $deb_arch
Maintainer: Runbrick <dev@runbrick.local>
Description: Local API client, toolbox, and load testing workbench
 Reva is a pure-Go desktop API client built with Viva.
EOF

if command -v dpkg-deb >/dev/null 2>&1; then
    dpkg-deb --build --root-owner-group "$deb_root" "$output_dir/reva-${version}-linux-${arch}.deb"
else
    echo "dpkg-deb not found; skipping .deb creation" >&2
fi
rm -rf "$deb_root"

# 3. RPM (.rpm) package
if command -v rpmbuild >/dev/null 2>&1; then
    rpm_top="$(pwd)/$output_dir/rpmbuild"
    rm -rf "$rpm_top"
    mkdir -p "$rpm_top/BUILD" "$rpm_top/RPMS" "$rpm_top/SOURCES" "$rpm_top/SPECS" "$rpm_top/SRPMS"
    cp "$output_dir/reva" "$output_dir/reva-run" "$output_dir/reva-load" "$rpm_top/SOURCES/"
    cp assets/icon.png "$rpm_top/SOURCES/reva.png"

    cat > "$rpm_top/SPECS/reva.spec" <<EOF
Name:           reva
Version:        $version
Release:        1%{?dist}
Summary:        Local API client and load testing workbench
License:        MIT
URL:            https://github.com/runbrick/Reva
BuildArch:      $rpm_arch

%description
Reva is a pure-Go desktop API client built with Viva.

%install
mkdir -p %{buildroot}/usr/bin
mkdir -p %{buildroot}/usr/share/applications
mkdir -p %{buildroot}/usr/share/icons/hicolor/256x256/apps
install -m 0755 %{_sourcedir}/reva %{buildroot}/usr/bin/reva
install -m 0755 %{_sourcedir}/reva-run %{buildroot}/usr/bin/reva-run
install -m 0755 %{_sourcedir}/reva-load %{buildroot}/usr/bin/reva-load
install -m 0644 %{_sourcedir}/reva.png %{buildroot}/usr/share/icons/hicolor/256x256/apps/reva.png
cat > %{buildroot}/usr/share/applications/reva.desktop <<'DESKTOP'
[Desktop Entry]
Name=Reva
Comment=Local API client and load testing workbench
Exec=/usr/bin/reva
Icon=reva
Terminal=false
Type=Application
Categories=Development;Network;
DESKTOP

%files
/usr/bin/reva
/usr/bin/reva-run
/usr/bin/reva-load
/usr/share/applications/reva.desktop
/usr/share/icons/hicolor/256x256/apps/reva.png
EOF

    rpmbuild --define "_topdir $rpm_top" --target "$rpm_arch" -bb "$rpm_top/SPECS/reva.spec"
    rpm_file=$(find "$rpm_top/RPMS" -name "*.rpm" | head -n 1)
    if [ -n "$rpm_file" ]; then
        cp "$rpm_file" "$output_dir/reva-${version}-linux-${arch}.rpm"
    fi
    rm -rf "$rpm_top"
else
    echo "rpmbuild not found; skipping .rpm creation" >&2
fi

ls -lh "$output_dir"/reva-"$version"-linux-"$arch".*
