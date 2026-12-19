#!/usr/bin/env bash
# Prepare the trusted worktree that contains this script. Never approve Pi rules.
set -euo pipefail
unset CDPATH

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.."
bin="$HOME/.local/bin"
for tool in git go make node npm python3 systemctl; do
    if ! command -v "$tool" >/dev/null; then
        echo "Install $tool before you run verification setup." >&2
        exit 1
    fi
done
if ! command -v zizmor >/dev/null || ! command -v shellcheck >/dev/null; then
    command -v uv >/dev/null || { echo "Install uv for zizmor and ShellCheck." >&2; exit 1; }
fi
case ":$PATH:" in
    *":$bin:"*) ;;
    *) echo "Add $bin to PATH for Git and Pi. Then run setup again." >&2; exit 1 ;;
esac
systemctl --user show --property=Version --value >/dev/null
node scripts/verification/paths.mjs --base >/dev/null

# Publish each complete binary without replacing an existing file or symlink.
mkdir -p "$bin"
stage=$(mktemp -d "$bin/.landman-setup.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
install_tool() {
    local name=$1 package=$2
    if command -v "$name" >/dev/null; then
        return
    fi
    echo "Install $package"
    local dest="$stage/$name"
    if [[ $package == *@* ]]; then
        GOENV=off GOWORK=off GOFLAGS='' GOBIN="$dest/bin" go install "$package"
    else
        uv pip install --no-config --no-build --target "$dest" "$package"
    fi
    ln -T "$dest/bin/$name" "$bin/$name"
}

install_tool actionlint github.com/rhysd/actionlint/cmd/actionlint@v1.7.7
install_tool errcheck github.com/kisielk/errcheck@v1.30.0
install_tool golangci-lint github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
install_tool gosec github.com/securego/gosec/v2/cmd/gosec@v2.30.0
install_tool govulncheck golang.org/x/vuln/cmd/govulncheck@v1.11.0
install_tool goose github.com/pressly/goose/v3/cmd/goose@v3.30.0
install_tool zizmor zizmor==1.6.0
install_tool shellcheck shellcheck-py==0.10.0.1

(
    cd ui
    npm ci --include=dev
    PLAYWRIGHT_BROWSERS_PATH=0 ./node_modules/.bin/playwright install chromium
)
python3 scripts/verification/local_checks.py install "$@"
python3 scripts/verification/local_checks.py status
printf '%s\n' 'In Pi, review the rules. Approve them only if you trust this worktree:' \
    /verify-rules /verify-trust '/verify-auto on' /verify-status
