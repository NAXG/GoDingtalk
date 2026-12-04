#!/usr/bin/env bash
set -euo pipefail

# 项目名称
PROJECT_NAME="GoDingtalk"
VERSION="${1:-v2.5.2}"

# 统一在仓库根目录构建
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}"

BUILD_DIR="build"
rm -rf "${BUILD_DIR}"
mkdir -p "${BUILD_DIR}"

# Windows 构建会把 ffmpeg 内嵌到可执行文件中，缺失时直接失败并给出提示
FFMPEG_ASSET="internal/cli/assets/ffmpeg.exe"
if [ ! -f "${FFMPEG_ASSET}" ]; then
    echo "错误: 缺少 ${FFMPEG_ASSET}（Windows 构建需要内嵌 ffmpeg）" >&2
    echo "请将 ffmpeg.exe 放到该路径后重试" >&2
    exit 1
fi

# 版本号通过 -ldflags 注入
VERSION_LDFLAG="-X github.com/super-cmd/godingtalk/internal/version.Version=${VERSION}"

build() {
    local goos="$1"
    local goarch="$2"
    local output="$3"
    local ldflags="$4"

    echo "Building ${output}..."
    GOOS="${goos}" GOARCH="${goarch}" go build -ldflags "${ldflags}" -o "${BUILD_DIR}/${output}" ./cmd/godingtalk
}

echo "Building ${PROJECT_NAME} ${VERSION}..."
echo "=================================="

# Windows AMD64（双击 GUI，带参数走 CLI，无控制台窗口）
build windows amd64 "${PROJECT_NAME}_${VERSION}_windows_amd64.exe" "-w -s -H windowsgui ${VERSION_LDFLAG}"

# Windows ARM64
build windows arm64 "${PROJECT_NAME}_${VERSION}_windows_arm64.exe" "-w -s -H windowsgui ${VERSION_LDFLAG}"

# macOS ARM64 (Apple Silicon)
build darwin arm64 "${PROJECT_NAME}_${VERSION}_darwin_arm64" "-w -s ${VERSION_LDFLAG}"

# macOS AMD64 (Intel)
build darwin amd64 "${PROJECT_NAME}_${VERSION}_darwin_amd64" "-w -s ${VERSION_LDFLAG}"

# Linux AMD64
build linux amd64 "${PROJECT_NAME}_${VERSION}_linux_amd64" "-w -s ${VERSION_LDFLAG}"

# Linux ARM64
build linux arm64 "${PROJECT_NAME}_${VERSION}_linux_arm64" "-w -s ${VERSION_LDFLAG}"

echo ""
echo "Build completed successfully!"
echo "=================================="
echo "Binaries are in the '${BUILD_DIR}' directory:"
ls -lh "${BUILD_DIR}/"
