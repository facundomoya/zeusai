#!/bin/sh
set -e

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) echo "Zeus has no build for $(uname -s)." >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) echo "Zeus has no build for $(uname -m)." >&2; exit 1 ;;
esac

dir="$HOME/.local/bin"
mkdir -p "$dir"
curl -fsSL "https://github.com/facundomoya/zeusai/releases/latest/download/zeusai-$os-$arch" -o "$dir/zeusai"
chmod +x "$dir/zeusai"
echo "Installed Zeus in $dir/zeusai"

case ":$PATH:" in
  *":$dir:"*) echo "Open a project folder and run: zeusai" ;;
  *) echo "Add $dir to your PATH, then open a project folder and run: zeusai" ;;
esac
