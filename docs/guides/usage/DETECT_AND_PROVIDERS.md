# 使用手册：发现校验、下载与渠道管理

> **所属系列**：[完整使用手册总览（USAGE）](../USAGE.md) · **适用版本**：`v1.4.13`

本篇详述本机 FFmpeg 发现与校验（`detect` / `validate`）、版本解析（`resolve`）、归档下载（`download`）与自定义来源管理（`provider`）。

---

## 1. 发现与校验本机 FFmpeg（`detect` / `validate`）

深度扫描参数（`--scan`、`--recursive`、`--roots`、`--max-depth`、`--max-files`、`--include-removable`、`--include-network`、`--no-validate`）为 `detect` 专属，避免污染其他只读命令。

```bash
# 标准发现（优先查受管 managed、环境变量、PATH 与常见位置，并校验三件套）
one-more-ffmpeg detect
one-more-ffmpeg detect --output-format json --detail standard

# 便携隔离模式（跳过宿主机环境变量与系统常见目录，或单关受管发现 --no-managed）
one-more-ffmpeg detect --isolated --output-format json
one-more-ffmpeg detect --no-managed --output-format json

# 深度目录扫描（仅在需要扫描自定义磁盘/目录时启用）
one-more-ffmpeg detect --scan --recursive --roots /opt/media --max-depth 3

# 校验指定目录或指定 ffmpeg 可执行文件（不触发深度扫描）
one-more-ffmpeg validate --dir /usr/local/bin
one-more-ffmpeg validate --ffmpeg /usr/bin/ffmpeg --output-format json
```

---

## 2. 版本解析（`resolve`）与归档下载（`download`）

```bash
# 解析默认渠道最新版元数据（Windows/Linux 默认 official，macOS 默认 martin-riedl）
one-more-ffmpeg resolve --output-format json > release.json

# 解析上游稳定版轨道或指定版本线
one-more-ffmpeg resolve --track stable --output-format json
one-more-ffmpeg resolve --track stable --release-line n9.1 --output-format json

# 按 release.json 下载（支持断点续传、低速自动切源、SHA-256 校验与 --speed-test）
one-more-ffmpeg download --release release.json --speed-test
```

> **许可证约束**：若解析或下载 `nonfree` 构建（如 Linux 下使用 `martin-riedl`），必须显式传递 `--allow-nonfree`，且仅供本机使用。

---

## 3. 渠道管理（`provider`）

### 3.1 查看全部渠道

```bash
one-more-ffmpeg provider list
one-more-ffmpeg provider list --output-format json
```

### 3.2 新增自定义 URL 渠道（`direct` / `directory`）

自定义渠道保存在 `<DataRoot>/providers.toml`，默认 dry-run，加 `--apply` 生效：

```bash
# 直链模式（固定单个归档 URL，必须传 --sha256，可选 --checksums-url）
one-more-ffmpeg provider add \
  --id internal-direct \
  --mode direct \
  --url https://mirror.example.com/ffmpeg/ffmpeg-linux64-gpl.tar.xz \
  --sha256 <64-hex-sha256> \
  --apply

# 目录模式（静态文件服务器自动索引平台包与 checksum.sha256；--name 指定产物前缀）
one-more-ffmpeg provider add \
  --id internal-dir \
  --mode directory \
  --name ffmpeg \
  --url https://mirror.example.com/ffmpeg-builds/ \
  --license-hint gpl \
  --apply
```

### 3.3 修改或清理自定义渠道

自定义渠道配置位于 `<DataRoot>/providers.toml`，可直接编辑或删除其中的 `[[providers]]` 条目后运行 `one-more-ffmpeg provider list` 验证。

> 详细规则见：[发现与校验参考](../../reference/DETECTION_AND_VALIDATION.md) · [内置渠道参考](../../reference/PROVIDERS.md) · [自定义 URL 规范](../../reference/CUSTOM_URL_SPEC.md) · [静态服务器部署样例](../../deployment/README.md)
