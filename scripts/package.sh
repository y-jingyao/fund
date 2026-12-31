#!/usr/bin/env bash
# 打包发布：构建前端 + 交叉编译 linux/amd64 后端（注入版本号）+ 生成 fund-app.tar.gz
# 用法: ./scripts/package.sh v1.0.0
set -euo pipefail

VERSION="${1:-dev}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

echo "==> 构建前端"
cd "${ROOT}/frontend"
npm run build

echo "==> 编译后端（linux/amd64，版本 ${VERSION}）"
cd "${ROOT}/backend"
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build \
  -ldflags "-s -w -X fundapp/internal/version.Version=${VERSION}" \
  -o "${ROOT}/fund-app/fund-server" ./cmd/server

echo "==> 组装 fund-app"
rm -rf "${ROOT}/fund-app/web"
cp -r "${ROOT}/frontend/dist" "${ROOT}/fund-app/web"
# 同步本地运行用的 backend/web（gitignore）
rm -rf "${ROOT}/backend/web"
cp -r "${ROOT}/frontend/dist" "${ROOT}/backend/web"

echo "==> 生成 fund-app.tar.gz"
cd "$ROOT"
tar -czf fund-app.tar.gz.new -C fund-app .
mv fund-app.tar.gz.new fund-app.tar.gz

echo "完成：${ROOT}/fund-app.tar.gz （版本 ${VERSION}）"
echo "发布到 GitHub Release 后即可在网页端'设置 → 版本与更新'中检查并更新："
echo "  gh release create ${VERSION} fund-app.tar.gz --title \"${VERSION}\" --notes \"更新说明\""
