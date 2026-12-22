#!/usr/bin/env sh
set -eu

REPO="${SHOWME_REPO:-Fl4nor/show-me}"
VERSION="${SHOWME_VERSION:-latest}"
INSTALL_DIR="${SHOWME_INSTALL_DIR:-$HOME/.local/bin}"

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"

case "$OS" in
  linux*)
    OS="linux"
    EXT=""
    ARCHIVE_EXT="tar.gz"
    ;;
  darwin*)
    OS="darwin"
    EXT=""
    ARCHIVE_EXT="tar.gz"
    ;;
  mingw*|msys*|cygwin*)
    OS="windows"
    EXT=".exe"
    ARCHIVE_EXT="zip"
    ;;
  *)
    echo "Unsupported OS: $OS" >&2
    exit 1
    ;;
esac

case "$ARCH" in
  x86_64|amd64) ARCH="x64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) echo "Unsupported architecture: $ARCH" >&2; exit 1 ;;
esac

if [ "$OS" = "windows" ]; then
  case "${PROCESSOR_ARCHITEW6432:-${PROCESSOR_ARCHITECTURE:-}}" in
    ARM64|arm64) ARCH="arm64" ;;
  esac
fi

BIN_NAME="showme${EXT}"
if [ -z "${SHOWME_INSTALL_DIR:-}" ]; then
  CURRENT="$(command -v showme || true)"
  case "$CURRENT" in
    "$HOME"/*/"$BIN_NAME"|"$HOME"/*/showme)
      CURRENT_DIR="$(cd "${CURRENT%/*}" && pwd -P)"
      case "$CURRENT_DIR" in
        "$(cd "$HOME" && pwd -P)"/*)
          if [ ! -L "$CURRENT" ] && [ -f "$CURRENT" ] && [ -w "$CURRENT_DIR" ]; then
            INSTALL_DIR="$CURRENT_DIR"
          fi
          ;;
      esac
      ;;
  esac
fi
LEGACY_ASSET="showme-${OS}-${ARCH}"
ASSET="${LEGACY_ASSET}.${ARCHIVE_EXT}"
if [ "$VERSION" = "latest" ]; then
  BASE_URL="https://github.com/${REPO}/releases/latest/download"
else
  BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

checksum_for() {
  awk -v f="$1" '$2 == f {print $1; exit}' "${TMP}/checksums.txt"
}

curl -fsSL "${BASE_URL}/checksums.txt" -o "${TMP}/checksums.txt"
EXPECTED="$(checksum_for "$ASSET")"
if [ -z "$EXPECTED" ] && [ "$OS" != "windows" ]; then
  # v0.1.0 shipped uncompressed executables.
  ASSET="$LEGACY_ASSET"
  ARCHIVE_EXT=""
  EXPECTED="$(checksum_for "$ASSET")"
fi
if [ -z "$EXPECTED" ]; then
  echo "Missing checksum for ${ASSET}" >&2
  exit 1
fi

echo "Downloading ${ASSET} from ${BASE_URL}..."
curl -fsSL "${BASE_URL}/${ASSET}" -o "${TMP}/${ASSET}"
if command -v sha256sum >/dev/null 2>&1; then
  ACTUAL="$(sha256sum "${TMP}/${ASSET}" | awk '{print $1}')"
else
  ACTUAL="$(shasum -a 256 "${TMP}/${ASSET}" | awk '{print $1}')"
fi
if [ "$EXPECTED" != "$ACTUAL" ]; then
  echo "Checksum mismatch for ${ASSET}" >&2
  exit 1
fi

if [ -z "$ARCHIVE_EXT" ]; then
  mv "${TMP}/${ASSET}" "${TMP}/${BIN_NAME}"
elif [ "$ARCHIVE_EXT" = "tar.gz" ]; then
  tar -xzf "${TMP}/${ASSET}" -C "${TMP}"
else
  if command -v unzip >/dev/null 2>&1; then
    unzip -q "${TMP}/${ASSET}" -d "${TMP}"
  elif command -v powershell.exe >/dev/null 2>&1; then
    SHOWME_ZIP="$(cygpath -w "${TMP}/${ASSET}")" SHOWME_EXTRACT_DIR="$(cygpath -w "${TMP}")" \
      powershell.exe -NoProfile -NonInteractive -Command 'Expand-Archive -LiteralPath $env:SHOWME_ZIP -DestinationPath $env:SHOWME_EXTRACT_DIR -Force -ErrorAction Stop'
  elif command -v tar >/dev/null 2>&1; then
    tar -xf "${TMP}/${ASSET}" -C "${TMP}"
  else
    echo "No zip extractor found (need unzip, tar, or powershell.exe)." >&2
    exit 1
  fi
fi

mkdir -p "$INSTALL_DIR"
chmod +x "${TMP}/${BIN_NAME}"
mv "${TMP}/${BIN_NAME}" "${INSTALL_DIR}/${BIN_NAME}"
if [ "$OS" = "windows" ]; then
  rm -f "${INSTALL_DIR}/showme" "${INSTALL_DIR}/showme.cmd"
fi

INSTALLED="${INSTALL_DIR}/${BIN_NAME}"
INSTALLED_VERSION="$("$INSTALLED" --version)"
echo "Installed showme ${INSTALLED_VERSION} to ${INSTALLED}"
USER_SHELL="${SHELL:-}"
case "${USER_SHELL##*/}" in
  bash|fish|zsh)
    if ! "$INSTALLED" completion "${USER_SHELL##*/}" --install; then
      echo "To set up Tab completion, see 'showme help completion'." >&2
    fi
    ;;
esac
HAS_SKILL=false
for SKILLS_DIR in .agents .claude .config/opencode .gemini/config .cursor .gemini .copilot; do
  SKILL_DIR="$HOME/$SKILLS_DIR/skills/show-me"
  if [ -f "$SKILL_DIR/SKILL.md" ]; then
    "$INSTALLED" install-skill --dir "$SKILL_DIR"
    HAS_SKILL=true
  fi
done
if [ "$HAS_SKILL" = false ]; then
  echo "Run 'showme skill install <agent>' to install the agent skill (see 'showme --help')."
fi
CURRENT="$(command -v showme || true)"
if [ -z "$CURRENT" ]; then
  echo "Add ${INSTALL_DIR} to your PATH."
elif [ ! "$CURRENT" -ef "$INSTALLED" ]; then
  echo "Your PATH selects ${CURRENT}. Put ${INSTALL_DIR} before its directory on your PATH." >&2
fi
