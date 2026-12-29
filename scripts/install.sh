#!/usr/bin/env bash
# Keyway one-line installer (Linux & macOS, amd64 & arm64)
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/geeyu/keyway/main/scripts/install.sh | bash
#
# Environment overrides:
#   KEYWAY_VERSION      Target release tag (default: latest GitHub release, e.g. v1.2.0)
#   KEYWAY_INSTALL_DIR  Destination directory (default: $HOME/.local/bin)
#   KEYWAY_REPO         GitHub repository (default: geeyu/keyway)

set -euo pipefail

REPO="${KEYWAY_REPO:-geeyu/keyway}"
INSTALL_DIR="${KEYWAY_INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${KEYWAY_VERSION:-}"

info() {
  printf '[keyway] %s\n' "$*"
}

warn() {
  printf '[keyway] WARNING: %s\n' "$*" >&2
}

fail() {
  printf '[keyway] ERROR: %s\n' "$*" >&2
  exit 1
}

require_cmd() {
  command -v "$1" >/dev/null 2>&1 || fail "Required command not found: $1"
}

detect_os() {
  local raw
  raw="$(uname -s | tr '[:upper:]' '[:lower:]')"
  case "$raw" in
    linux)  printf 'linux' ;;
    darwin) printf 'darwin' ;;
    *)
      fail "Unsupported OS: ${raw}. For Windows, download the .zip archive from https://github.com/${REPO}/releases"
      ;;
  esac
}

detect_arch() {
  local raw
  raw="$(uname -m)"
  case "$raw" in
    x86_64|amd64)  printf 'amd64' ;;
    aarch64|arm64) printf 'arm64' ;;
    *)
      fail "Unsupported architecture: ${raw}. Supported: amd64, arm64."
      ;;
  esac
}

curl_fetch() {
  local url="$1"
  local out="$2"
  local auth_args=()
  if [ -n "${GITHUB_TOKEN:-}" ]; then
    auth_args=(-H "Authorization: Bearer ${GITHUB_TOKEN}")
  fi
  curl -fsSL --retry 3 --retry-delay 1 \
    -H "Accept: application/vnd.github+json" \
    -H "User-Agent: keyway-installer" \
    "${auth_args[@]}" \
    -o "$out" "$url"
}

resolve_version() {
  if [ -n "$VERSION" ]; then
    case "$VERSION" in
      v*) printf '%s' "$VERSION" ;;
      *)  printf 'v%s' "$VERSION" ;;
    esac
    return
  fi

  local api_url="https://api.github.com/repos/${REPO}/releases/latest"
  local meta_file="${TMP_DIR}/release.json"
  if ! curl_fetch "$api_url" "$meta_file"; then
    fail "Failed to query latest release from ${api_url}. Set KEYWAY_VERSION=vX.Y.Z to pin a release."
  fi

  local tag
  tag="$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$meta_file" | head -n 1)"
  if [ -z "$tag" ]; then
    fail "Could not parse tag_name from GitHub Releases response. Set KEYWAY_VERSION=vX.Y.Z explicitly."
  fi
  printf '%s' "$tag"
}

compute_sha256() {
  local file="$1"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$file" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$file" | awk '{print $1}'
  else
    fail "Neither sha256sum nor shasum is installed; cannot verify archive integrity."
  fi
}

main() {
  require_cmd curl
  require_cmd tar

  if ! command -v sha256sum >/dev/null 2>&1 && ! command -v shasum >/dev/null 2>&1; then
    fail "SHA-256 tool missing: install sha256sum or shasum before running this installer."
  fi

  local os arch
  os="$(detect_os)"
  arch="$(detect_arch)"

  TMP_DIR="$(mktemp -d)"
  cleanup() {
    rm -rf "${TMP_DIR:-}"
  }
  trap cleanup EXIT INT TERM

  local tag
  tag="$(resolve_version)"

  local asset="keyway_${tag}_${os}_${arch}.tar.gz"
  local base_url="https://github.com/${REPO}/releases/download/${tag}"
  local archive_path="${TMP_DIR}/${asset}"
  local sums_path="${TMP_DIR}/SHA256SUMS.txt"

  info "Installing Keyway ${tag} (${os}/${arch}) into ${INSTALL_DIR}"
  info "Downloading ${asset}..."
  curl_fetch "${base_url}/${asset}" "$archive_path" \
    || fail "Failed to download ${base_url}/${asset}"

  info "Downloading SHA256SUMS.txt..."
  curl_fetch "${base_url}/SHA256SUMS.txt" "$sums_path" \
    || fail "Failed to download ${base_url}/SHA256SUMS.txt"

  local expected actual
  expected="$(awk -v f="$asset" '$2 == f || $2 == ("*" f) { print tolower($1); exit }' "$sums_path")"
  if [ -z "$expected" ]; then
    fail "Checksum entry for ${asset} not found in SHA256SUMS.txt; aborting."
  fi

  actual="$(compute_sha256 "$archive_path" | tr '[:upper:]' '[:lower:]')"
  if [ "$expected" != "$actual" ]; then
    fail "SHA-256 mismatch for ${asset}! Expected ${expected}, got ${actual}."
  fi
  info "SHA-256 verified (${actual:0:12}...)"

  local extract_dir="${TMP_DIR}/extract"
  mkdir -p "$extract_dir"
  tar -xzf "$archive_path" -C "$extract_dir"

  local extracted_bin="${extract_dir}/keyway_${tag}_${os}_${arch}/keyway"
  if [ ! -f "$extracted_bin" ]; then
    extracted_bin="$(find "$extract_dir" -maxdepth 3 -type f -name keyway | head -n 1 || true)"
  fi
  if [ -z "$extracted_bin" ] || [ ! -f "$extracted_bin" ]; then
    fail "Binary 'keyway' not found inside ${asset}."
  fi

  if ! mkdir -p "$INSTALL_DIR" 2>/dev/null; then
    fail "Cannot create ${INSTALL_DIR}. Re-run with appropriate permissions or set KEYWAY_INSTALL_DIR=\$HOME/.local/bin."
  fi
  if [ ! -w "$INSTALL_DIR" ]; then
    fail "Directory ${INSTALL_DIR} is not writable. Set KEYWAY_INSTALL_DIR=\$HOME/.local/bin or run with elevated privileges."
  fi

  local tmp_target="${INSTALL_DIR}/keyway.new.$$"
  local final_target="${INSTALL_DIR}/keyway"
  cp "$extracted_bin" "$tmp_target"
  chmod 0755 "$tmp_target"
  mv -f "$tmp_target" "$final_target"

  info "Installed: ${final_target}"
  if "$final_target" version >/dev/null 2>&1; then
    info "$("$final_target" version)"
  fi

  case ":${PATH}:" in
    *":${INSTALL_DIR}:"*) ;;
    *)
      echo ""
      warn "${INSTALL_DIR} is not in your PATH."
      printf '  Add it to your shell profile (~/.bashrc or ~/.zshrc):\n'
      printf '    export PATH="%s:$PATH"\n' "$INSTALL_DIR"
      ;;
  esac

  cat <<'EOF'

Next steps:
  Server mode (Linux / NAS / home server):
    1. keyway daemon install          # or run in foreground: keyway serve --port 1314
    2. Open http://<host-ip>:1314/_/auth/setup (or run: keyway init) to set password + TOTP
    3. keyway doctor && keyway ports  # verify setup and discover local services to mount
    4. keyway share ./report.html --slug demo --permanent  # decoupled /s/<key>/ share

  Client mode (macOS / daily laptop):
    1. keyway remote init --ssh <gateway-host>
    2. keyway remote status
    3. keyway expose 5173 --share 1h  # share a local dev port via private SSH tunnel
EOF
}

main "$@"
