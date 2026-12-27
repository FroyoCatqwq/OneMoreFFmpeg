# 上手教程：下载渠道（Provider）与自定义来源

> **所属系列**：[零基础教程总览（HOWTO）](../HOWTO.md) · **适用版本**：`v1.4.11`

OneMoreFFmpeg 通过 **Provider（渠道）** 决定从哪里获取 FFmpeg。本篇带你掌握内置渠道、轨道切换与自建内网/镜像源接入。

---

## 1. 查看当前可用渠道

```bash
one-more-ffmpeg provider list
```

默认内置两个官方渠道：

| 渠道名 | 默认适用平台 | 说明 |
|---|---|---|
| `official` | Windows / Linux | 上游 FFmpeg-Builds（支持 `daily` 每日快照与 `--track stable` 稳定版） |
| `martin-riedl` | macOS（默认）/ Linux（可选） | Martin Riedl 官方多包构建；Linux 上使用 nonfree 构建需显式加 `--allow-nonfree` |

---

## 2. 切换 `daily` 与 `stable` 轨道

`daily`（每日构建）与 `stable`（上游稳定版，如 `n9.1`）在同一数据目录中**严格互斥**：

- 首次安装稳定版：

```bash
one-more-ffmpeg one-install --track stable --speed-test
```

- 如果本机已安装 `daily` 轨道，直接再跑 `one-install --track stable` 会被安全门禁拦截（`OMF-E7001`）。请改用 `upgrade` 平滑切换轨道：

```bash
# 从 daily 切换到 stable
one-more-ffmpeg upgrade --track stable

# 切回 daily
one-more-ffmpeg upgrade --track daily
```

---

## 3. 注册自定义 URL 渠道（内网 / 自托管镜像）

企业内网或离线环境可注册自己的 HTTP/HTTPS 下载源，支持两种模式：

### 模式 A：直链模式（`direct`）

适合只有一个固定归档 URL 的场景（**必须提供 `--sha256` 64 位十六进制哈希锁定资产**）：

```bash
# 先预览（默认 dry-run）
one-more-ffmpeg provider add \
  --id corp-ffmpeg \
  --mode direct \
  --url https://mirror.example.com/ffmpeg/ffmpeg-linux64-gpl.tar.xz \
  --sha256 <64-hex-sha256>

# 确认无误后加 --apply 保存到 providers.toml
one-more-ffmpeg provider add \
  --id corp-ffmpeg \
  --mode direct \
  --url https://mirror.example.com/ffmpeg/ffmpeg-linux64-gpl.tar.xz \
  --sha256 <64-hex-sha256> \
  --apply
```

### 模式 B：目录模式（`directory`）

适合 Nginx / Apache / Caddy 静态文件服务器托管多个平台压缩包与 `checksum.sha256`（`--name` 指定产物文件名前缀，如 `ffmpeg`）：

```bash
one-more-ffmpeg provider add \
  --id corp-dir \
  --mode directory \
  --name ffmpeg \
  --url https://mirror.example.com/ffmpeg-builds/ \
  --license-hint gpl \
  --apply
```

注册后即可像内置渠道一样使用：

```bash
one-more-ffmpeg resolve --provider corp-dir --output-format json
one-more-ffmpeg one-install --provider corp-dir
```

---

## 4. 管理与清理自定义渠道

自定义渠道条目以标准 TOML 格式保存在 `<DataRoot>/providers.toml` 中；如需修改或移除某条自定义渠道，直接编辑 `<DataRoot>/providers.toml` 对应 `[[providers]]` 块后运行 `one-more-ffmpeg provider list` 核对即可。

> 静态文件服务器配置样例见 [`docs/deployment/README.md`](../../deployment/README.md)；完整参数与规范见：[发现与渠道管理手册](../usage/DETECT_AND_PROVIDERS.md) · [自定义 URL 规范](../../reference/CUSTOM_URL_SPEC.md)
