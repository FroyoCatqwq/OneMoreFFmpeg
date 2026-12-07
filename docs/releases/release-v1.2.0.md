# v1.2.0（2026-12-07，正式版）

架构模块化重构与 Go 1.20–1.27 全量现代化版本。CLI 外部契约保持 18 命令 / 17 个 `/v1` schema、错误码（`OMF-E*`/`OMF-W*`）、退出码（`0/1/2/130`）与 `<data-root>` 目录布局完全兼容。
产物：Windows x64 / Linux x64 二进制、`SHA256SUMS.txt`、build provenance（手动下载，无包管理器）。

## 主要变更

- **Modular Monolith 目录重组**：重划为 `internal/{core,infra,app,feature,cli,testutil}` 分层结构（35 个 package），移除 dead code `internal/deps`；新增 `internal/app` 统一编排 `install` / `uninstall` / `env` / `journal` 跨模块写事务，并收拢生产路径中唯一的 `lock.DataRoot` 持有边界（CLI 扇出由 22 降至 19）。
- **依赖方向与缓存收口**：消除 `contracts -> capabilities`、`platform -> model`、`download/selfupdate -> output` 逆向依赖；将 `cache.Store`（`otter/v2`）实际接入 `capabilities` 缓存路径；移除未使用导出接口。
- **安全与事务硬化**：
  - 归档解压引入 Go 1.24/1.25 `os.OpenRoot` / `*os.Root` 目录沙箱约束，同时保留 `safePath` 与 `NoSymlinkComponents` 精确报错（`OMF-E5002`）；
  - 新增 `internal/infra/netpolicy` 隔离控制平面（Strict HTTPS）与自定义源（`http`/`https`），修复重定向目标校验顺序、阻止跨链降级并重校验回调后的 `req.URL`；
  - 新增 `internal/infra/fsatomic` 统一普通原子写语义；`selfupdate` 增加独立 `.update.lock` 互斥锁、`crypto/rand` 临时状态文件名与 `OMF-E*` 错误包装。
- **Go 1.20–1.27 全量语法与标准库重写**：全面采用 `errors.AsType[T]`、Go 1.26 `new(expr)`、`slices` / `maps` / `cmp.Or`、`strings.SplitSeq` / `Cut` / `CutPrefix` / `CutSuffix`、`sync.OnceFunc`、`errors.Join`、`errors.Is(..., os.ErrNotExist|os.ErrPermission)`，以及测试套件 `t.Context()` 迁移（`go fix -diff ./...` 双端 clean）。
- **依赖与文档同步**：升级 `go-pretty/v6`（`v6.9.5`）、`klauspost/compress`（`v1.20.5`）、`tidwall/pretty`（`v1.3.1`）、`ulikunitz/xz`（`v0.5.18`）；修复 Windows 8.3 短路径断言并实现 `cmd/one-more-ffmpeg` 隔离覆盖率统计；同步更新架构、reference、man 页与 golden 示例。

## 安装

```bash
# Linux
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.0/one-more-ffmpeg-v1.2.0-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.0/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
```

Windows 下载 `one-more-ffmpeg-v1.2.0-windows-amd64.exe` 并按 `SHA256SUMS.txt` 校验。
详见 [`安装指南`](../guides/INSTALL.md)。

## 验证

Windows（`go1.27.4 windows/amd64`）与 WSL2 Arch Linux 全套 `gofmt`、`go fix -diff`、`go vet`、`golangci-lint`、`go test -count=1 ./...`、Clang+LLD `-race`、fuzz 短跑及 `CGO_ENABLED=0` 双平台交叉编译全部通过。
