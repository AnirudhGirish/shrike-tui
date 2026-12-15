#!/bin/sh
# shrike installer — one command from a fresh machine to "ready to flash":
#
#   curl -fsSL https://raw.githubusercontent.com/AnirudhGirish/shrike-tui/main/install.sh | sh
#
# or, from a source checkout:   ./install.sh
#
# It installs the `shrike` binary, puts it on your PATH, then runs
# `shrike setup`, which installs the open-source tools, Rosetta 2 (Apple
# Silicon), finds Renesas Go Configure and checks your board. Safe to re-run.
#
# Environment:
#   SHRIKE_BIN_DIR    install directory (default: where shrike already is, else ~/.local/bin)
#   SHRIKE_VERSION    release tag to install (default: latest)
#   SHRIKE_REPO       GitHub repo (default: AnirudhGirish/shrike-tui)
#   SHRIKE_NO_SETUP=1 only install the binary
# Arguments are passed to `shrike setup` (e.g. --yes, --all, --no-board).
set -eu

REPO="${SHRIKE_REPO:-AnirudhGirish/shrike-tui}"
VERSION="${SHRIKE_VERSION:-latest}"

if [ -t 1 ]; then c1='\033[1;36m' c2='\033[1;33m' c3='\033[1;31m' c0='\033[0m'; else c1='' c2='' c3='' c0=''; fi
say()  { printf "${c1}==>${c0} %s\n" "$*"; }
warn() { printf "${c2}warning:${c0} %s\n" "$*" >&2; }
die()  { printf "${c3}error:${c0} %s\n" "$*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

# ---- platform ---------------------------------------------------------------
os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  darwin|linux) ;;
  *) die "unsupported OS '$os' — on Windows use: go install github.com/$REPO/cmd/shrike@latest && shrike setup" ;;
esac
arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) die "unsupported CPU '$arch'" ;;
esac
# A Rosetta-translated shell on Apple Silicon reports x86_64; prefer native.
if [ "$os" = darwin ] && [ "$arch" = amd64 ] && [ "$(sysctl -in sysctl.proc_translated 2>/dev/null)" = 1 ]; then
  arch=arm64
fi

# ---- install directory ----------------------------------------------------
if [ -n "${SHRIKE_BIN_DIR:-}" ]; then
  bindir=$SHRIKE_BIN_DIR
elif have shrike && [ -w "$(dirname "$(command -v shrike)")" ]; then
  bindir=$(dirname "$(command -v shrike)")       # upgrade in place
else
  bindir="$HOME/.local/bin"
fi
mkdir -p "$bindir"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

# ---- get the binary ---------------------------------------------------------
here=$(cd "$(dirname "$0")" 2>/dev/null && pwd || true)
built=""
if [ -n "$here" ] && [ -f "$here/go.mod" ] && [ -d "$here/cmd/shrike" ] && have go; then
  say "building from source in $here"
  ver=$(git -C "$here" describe --tags --always --dirty 2>/dev/null || echo dev)
  (cd "$here" && go build -trimpath -ldflags "-s -w -X github.com/AnirudhGirish/shrike-tui/internal/cli.Version=$ver" -o "$tmp/shrike" ./cmd/shrike) \
    || die "go build failed"
  built=1
else
  asset="shrike-$os-$arch"
  if [ "$VERSION" = latest ]; then
    base="https://github.com/$REPO/releases/latest/download"
  else
    base="https://github.com/$REPO/releases/download/$VERSION"
  fi
  fetch() {
    if have curl; then curl -fsSL --retry 3 -o "$2" "$1"
    elif have wget; then wget -q -O "$2" "$1"
    else die "need curl or wget"; fi
  }
  say "downloading $asset ($VERSION)"
  if fetch "$base/$asset" "$tmp/shrike" 2>/dev/null; then
    if fetch "$base/checksums.txt" "$tmp/checksums.txt" 2>/dev/null; then
      want=$(grep " $asset\$" "$tmp/checksums.txt" | cut -d' ' -f1)
      if have sha256sum; then got=$(sha256sum "$tmp/shrike" | cut -d' ' -f1)
      else got=$(shasum -a 256 "$tmp/shrike" | cut -d' ' -f1); fi
      [ -n "$want" ] && [ "$want" = "$got" ] || die "checksum mismatch for $asset"
      say "checksum verified"
    else
      warn "no checksums.txt in the release; skipping verification"
    fi
    built=1
  elif have go; then
    say "no prebuilt binary; building with go install"
    GOBIN="$tmp" go install "github.com/$REPO/cmd/shrike@$VERSION" || die "go install failed"
    built=1
  else
    die "could not download $asset and Go is not installed.
  Install Go (https://go.dev/dl/) and re-run, or download a release binary manually."
  fi
fi
[ -n "$built" ] || die "no binary produced"
chmod +x "$tmp/shrike"
mv -f "$tmp/shrike" "$bindir/shrike"
say "installed $("$bindir/shrike" --version 2>/dev/null || echo shrike) → $bindir/shrike"

# ---- PATH -------------------------------------------------------------------
case ":$PATH:" in
  *":$bindir:"*) ;;
  *)
    shell=$(basename "${SHELL:-sh}")
    case "$shell" in
      zsh)  rc="$HOME/.zshrc" ;;
      bash) if [ "$os" = darwin ]; then rc="$HOME/.bash_profile"; else rc="$HOME/.bashrc"; fi ;;
      fish) rc="$HOME/.config/fish/config.fish" ;;
      *)    rc="$HOME/.profile" ;;
    esac
    line="export PATH=\"$bindir:\$PATH\""
    [ "$shell" = fish ] && line="fish_add_path $bindir"
    if [ -f "$rc" ] && grep -Fq "$bindir" "$rc"; then
      :
    else
      mkdir -p "$(dirname "$rc")"
      printf '\n# added by shrike installer\n%s\n' "$line" >> "$rc"
      say "added $bindir to PATH in $rc (open a new terminal, or: source $rc)"
    fi
    PATH="$bindir:$PATH"; export PATH
    ;;
esac

# ---- setup ------------------------------------------------------------------
if [ "${SHRIKE_NO_SETUP:-}" = 1 ]; then
  say "done. Next: shrike setup"
  exit 0
fi
say "running: shrike setup $*"
# When piped from curl, stdin is this script; give setup the real terminal so
# it can ask questions and sudo can read your password.
if [ ! -t 0 ] && [ -r /dev/tty ] && ( : < /dev/tty ) 2>/dev/null; then
  exec "$bindir/shrike" setup "$@" < /dev/tty
fi
exec "$bindir/shrike" setup "$@"
