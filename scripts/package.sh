#!/bin/sh
# Build a reproducible, single-binary release for the Linux gateway host.
set -eu
cd "$(dirname "$0")/.."
version=${1:?usage: scripts/package.sh VERSION}
case "$version" in *[!a-zA-Z0-9.+_-]*) echo 'invalid version' >&2; exit 2;; esac
name="wayport-$version-linux-amd64"
mkdir -p dist
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/$name"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -trimpath -buildvcs=false \
  -ldflags "-s -w -buildid= -X main.version=$version" -o "$tmp/$name/wayport" ./cmd/wayport
cp deploy/wayport.service deploy/wayport.yaml deploy/wayport.env.example docs/zh-CN/dify-release.md scripts/acceptance.py scripts/playground_lab.py LICENSE "$tmp/$name/"
python3 - "$tmp/$name" "dist/$name.tar.gz" <<'PY'
import gzip, hashlib, io, pathlib, sys, tarfile
src, archive = map(pathlib.Path, sys.argv[1:])
files = sorted(src.iterdir())
(src / "SHA256SUMS").write_text("".join(f"{hashlib.sha256(f.read_bytes()).hexdigest()}  {f.name}\n" for f in files))
with archive.open("wb") as raw, gzip.GzipFile(filename="", mode="wb", fileobj=raw, mtime=0) as gz, tarfile.open(fileobj=gz, mode="w|") as tar:
    for f in sorted(src.iterdir()):
        data = f.read_bytes()
        entry = tarfile.TarInfo(f"{src.name}/{f.name}")
        entry.size, entry.mode = len(data), (0o755 if f.name == "wayport" else 0o644)
        tar.addfile(entry, io.BytesIO(data))
print(hashlib.sha256(archive.read_bytes()).hexdigest(), archive)
PY
