# PVE `euler-22-os-amd64`（openEuler 22.03 LTS-SP4）实测命令审计与报告

> **文档定位**：记录在 Proxmox VE（PVE）虚拟化服务器 `100.71.211.41` 上对 `euler-22-os-amd64`（VMID `102`、`192.168.1.114`）执行的全部命令、三类权限账号（无 `sudo` 普通用户 / 有 `sudo` 普通用户 / `root`）端到端测试结果与发现。
> **操作边界**：严格仅操作目标虚拟机 `euler-22-os-amd64`（VMID `102`），未触碰 PVE 上任何其他虚拟机；未修改 VM 102 的 CPU/内存/网络配置（全部为只读查询 + SSH 跳板连接）；所有密码已脱敏。

---

## 1. 环境基线（只读核查）

### 1.1 PVE 宿主机执行的命令（`root@100.71.211.41`）

仅执行两条只读查询命令，确认目标 VM 状态与硬件配置，未执行任何 `qm set` / `qm stop` / `qm reset` 写操作：

```bash
qm list | grep -E 'VMID|euler-22-os-amd64'
qm config 102
```

- **结果**：VMID `102`，名称 `euler-22-os-amd64`，状态 `running`，CPU `1 core (Nehalem, x86-64-v2)`，内存 `1536 MiB`（`balloon: 0`），磁盘 `40G virtio-scsi`，网络 `virtio (vmbr0)`。

### 1.2 虚拟机内基线检查（经 PVE `direct-tcpip` 跳板连入 `root@192.168.1.114`）

```bash
cat /etc/os-release
uname -a
ldd --version | head -n 1
nproc
free -m
df -h / /tmp
cat /etc/shells
command -v ffmpeg ffprobe ffplay zsh fish python3 curl sudo || true
ls -l /bin/sh
curl -sI -m 8 https://api.github.com | head -n 5 || true
```

- **系统规格**：`openEuler 22.03 (LTS-SP4)` · Kernel `5.10.0-346.0.0.247.oe2203sp4.x86_64` · `glibc 2.34` · `1 vCPU` · `889 MiB RAM`（可用 `606 MiB`，Swap `3063 MiB`）· `/` 剩余 `30G` · 初始无 `ffmpeg`/`ffprobe`/`ffplay` · `/bin/sh -> bash` · `https://api.github.com` 返回 `HTTP/2 200`。

---

## 2. 二进制部署与测试账号准备（`root@192.168.1.114`）

通过 SFTP 将本地交叉编译的静态二进制 `dist/one-more-ffmpeg-linux-amd64`（`CGO_ENABLED=0 GOAMD64=v2`，34,558,215 字节）上传至 `/usr/local/bin/one-more-ffmpeg-bin`（`chmod 0755`），并创建两个全新测试账号：

```bash
id omf_sudo >/dev/null 2>&1 || useradd -m -s /bin/bash -G wheel omf_sudo
echo 'omf_sudo ALL=(ALL) NOPASSWD: ALL' > /etc/sudoers.d/omf_sudo
chmod 0440 /etc/sudoers.d/omf_sudo
visudo -cf /etc/sudoers.d/omf_sudo

id omf_nosudo >/dev/null 2>&1 || useradd -m -s /bin/bash omf_nosudo

/usr/local/bin/one-more-ffmpeg-bin version
id omf_sudo
id omf_nosudo
```

- **结果**：`visudo -cf` 解析正确；`omf_sudo`（`wheel` + 免密 sudo）与 `omf_nosudo`（无 sudo）创建成功；静态二进制正常输出版本信息。

---

## 3. 场景 A：无 `sudo` 普通用户（`omf_nosudo`）零基础全流程

所有命令均在 `unset GITHUB_TOKEN GH_TOKEN`（无任何 GitHub Token）环境下以 `su - omf_nosudo` 执行：

### 3.1 零基础探测、严格 Shell 探测、权限边界与首次安装

```bash
BIN=/usr/local/bin/one-more-ffmpeg-bin
unset GITHUB_TOKEN GH_TOKEN

# 1) 全新环境基线
"$BIN" version
"$BIN" --output-format json doctor
"$BIN" --output-format json hardware
"$BIN" --output-format json provider list

# 2) 严格 Shell 探测（bash 通过；/bin/sh 即使软链到 bash 也严格拒绝；显式 sh/cmd 均拒绝）
bash -c "\"$BIN\" completion detect"
/bin/sh -c "\"$BIN\" completion detect; echo INNER_RC=\$?"
"$BIN" completion sh
"$BIN" completion cmd
bash -c "\"$BIN\" completion install"

# 3) 权限边界：未提权执行 --system --apply 必须返回 OMF-E6003
"$BIN" --output-format json env set --system --apply

# 4) 首次预览与真实一键安装（用户级，无 GITHUB_TOKEN）
"$BIN" --output-format json one-install --dry-run
"$BIN" --output-format json one-install
ls -la ~/.local/bin/ ~/.local/share/onemoreffmpeg/
```

- **结果**：
  - `doctor` 正确报告未安装（`healthy=false`）；`hardware` 正确识别 `1 core / 889 MiB`。
  - `bash` 探测为 `bash`（`exit=0`）并成功写入 `~/.bashrc` 补全块；`/bin/sh` 实测 `/proc/$$/comm = sh`，严格返回 `OMF-E7005`（`exit=2`）；`completion sh` / `completion cmd` 均返回 `OMF-E7005`（`exit=2`）。
  - `env set --system --apply` 严格返回 `OMF-E6003`（`exit=2`），不静默提权。
  - 真实 `one-install` 耗时 **40 s**（1 vCPU 含下载、SHA-256 校验与 `.tar.xz` 解压），成功写入 `~/.local/bin/{ffmpeg,ffprobe,ffplay,one-more-ffmpeg}` 受管 shim 及 `current -> apps/official/latest/98928cff357eed0a` 软链。

### 3.2 安装后全命令、缓存治理、RPC 与 MCP 验证

```bash
export PATH="$HOME/.local/bin:$PATH"
unset GITHUB_TOKEN GH_TOKEN
BIN=one-more-ffmpeg

which one-more-ffmpeg ffmpeg ffprobe ffplay
ffmpeg -version | head -n 1
"$BIN" --output-format json doctor

# 冷只读 detect（验证不写磁盘缓存）
rm -rf ~/.cache/onemoreffmpeg/detect-probes
"$BIN" --output-format json detect
test -d ~/.cache/onemoreffmpeg/detect-probes && echo YES || echo NO

# 实时 validate（绝不缓存）
"$BIN" --output-format json validate

# capabilities 冷启动 -> 热命中 -> detect L2 热命中 -> 全子命令与 --no-cache
"$BIN" --output-format json capabilities encoders
"$BIN" --output-format json capabilities encoders
"$BIN" --output-format json detect
"$BIN" --output-format json --where 'name == "libx264"' capabilities encoders
"$BIN" --output-format json capabilities topic encoder=libx264
"$BIN" --output-format json capabilities common-args -crf
"$BIN" --output-format json capabilities check-args -c:v libx264 -crf 23 -f mp4
"$BIN" --output-format json capabilities inspect "-vf scale=1280:720 -c:v libx264 -f mp4"
"$BIN" --output-format json capabilities batch list:encoders topic:encoder=libx264 common-args:-crf
"$BIN" --output-format json --no-cache capabilities encoders

# preflight / env / journal / 无 token update
"$BIN" --output-format json preflight --format mp4 --encoder libx264 --encoder aac
"$BIN" --output-format json preflight --filter scale
"$BIN" --output-format json env status
"$BIN" --output-format json journal list
"$BIN" --output-format json update --check --prerelease

# Connect-RPC v2 (UDS, JSON & CBOR)
"$BIN" serve --listen unix:///tmp/omf-nosudo.sock --ready-file /tmp/omf-nosudo-ready.json &
"$BIN" --output-format json client --endpoint unix:///tmp/omf-nosudo.sock --rpc-codec json ping
"$BIN" --output-format json client --endpoint unix:///tmp/omf-nosudo.sock --rpc-codec cbor ping
"$BIN" --output-format json client --endpoint unix:///tmp/omf-nosudo.sock --rpc-codec cbor call Detect
"$BIN" --output-format json client --endpoint unix:///tmp/omf-nosudo.sock --rpc-codec cbor call Hardware

# MCP stdio (initialize + tools/list + ffmpeg_detect + ffmpeg_capabilities_list)
# 通过 python3 subprocess 向 `one-more-ffmpeg mcp serve` 发送 JSON-RPC 请求

# 一键彻底卸载与补全清理
"$BIN" --output-format json one-uninstall --purge
/usr/local/bin/one-more-ffmpeg-bin completion uninstall
```

- **结果（全部通过）**：
  - `doctor` `healthy=true`（6 项全绿）；`validate` `status=healthy`（4041 ms 实时执行）。
  - **1-vCPU 缓存加速实测**：`detect` 冷只读 `4030 ms`（且确认 `detect-probes` 缓存目录 **0 写入**）→ `capabilities encoders` 冷 `3993 ms`（233 项）→ `capabilities encoders` 热 **`56 ms`**（**71× 加速**）→ `detect` 热 **`21 ms`**（**192× 加速**）。
  - `--where`、`topic`、`common-args`、`check-args`、`inspect`、`batch`、`--no-cache`、`preflight`、`env status`、`journal list`、`update --check --prerelease` 均 `ok=true`。
  - Connect-RPC v2 UDS（JSON & CBOR）与 MCP stdio（7 个工具、`ffmpeg_detect`、`ffmpeg_capabilities_list`）全部通过。
  - `one-uninstall --purge` 与 `completion uninstall` 干净清除全部受管 shim 与 rc 块。

---

## 4. 场景 B：有 `sudo` 权限的普通用户（`omf_sudo`）

```bash
BIN=/usr/local/bin/one-more-ffmpeg-bin
unset GITHUB_TOKEN GH_TOKEN

# 1) 未显式使用 sudo 时，--system --apply 仍拒绝（绝不静默提权）
"$BIN" --output-format json env set --system --apply

# 2) 使用 sudo 预览系统级安装
sudo "$BIN" --output-format json one-install --system --dry-run

# 3) 严格 Shell 探测
bash -c "\"$BIN\" completion detect"
/bin/sh -c "\"$BIN\" completion detect; true"

# 4) 普通用户级安装、校验与卸载
"$BIN" --output-format json one-install
export PATH="$HOME/.local/bin:$PATH"
one-more-ffmpeg --output-format json doctor
one-more-ffmpeg --output-format json validate
one-more-ffmpeg --output-format json capabilities encoders
one-more-ffmpeg --output-format json one-uninstall --purge
```

- **结果**：未提权 `--system --apply` 返回 `OMF-E6003`；`sudo one-install --system --dry-run` 正常返回预览计划；`/bin/sh` 返回 `OMF-E7005`；用户级 `one-install`（37 s）、`doctor`/`validate`/`capabilities`/`one-uninstall --purge` 全部通过。

---

## 5. 场景 C：`root` 用户（系统级 `--system` 安装、跨用户实测与彻底清理）

```bash
BIN=/usr/local/bin/one-more-ffmpeg-bin
unset GITHUB_TOKEN GH_TOKEN

# 1) root 严格 Shell 探测
bash -c "\"$BIN\" completion detect"
/bin/sh -c "\"$BIN\" completion detect; rc=\$?; exit \$rc"

# 2) root 系统级安装
"$BIN" --output-format json one-install --system
ls -la /usr/local/bin/ /etc/profile.d/onemoreffmpeg.sh
stat -c '%a %U:%G %n' /root /root/.local /root/.local/share/onemoreffmpeg

# 3) root 全套命令 + RPC (CBOR) + MCP
one-more-ffmpeg --output-format json doctor
one-more-ffmpeg --output-format json validate
one-more-ffmpeg --output-format json capabilities encoders
one-more-ffmpeg --output-format json capabilities encoders
one-more-ffmpeg --output-format json preflight --format mp4 --encoder libx264 --encoder aac
one-more-ffmpeg --output-format json update --check --prerelease
# UDS serve + client (CBOR ping / Detect) + mcp serve (ffmpeg_detect)

# 4) 跨用户访问实测
su - omf_nosudo -c '/usr/local/bin/ffmpeg -version'

# 5) 彻底卸载与清理测试环境
one-more-ffmpeg --output-format json one-uninstall --system --purge
userdel -r omf_nosudo
userdel -r omf_sudo
rm -f /etc/sudoers.d/omf_sudo /usr/local/bin/one-more-ffmpeg-bin
```

- **结果**：
  - `root` 下 `one-install --system`（37 s）、`/usr/local/bin/*` shim、`/etc/profile.d/onemoreffmpeg.sh`、`doctor`、`validate`、`capabilities`、`preflight`、`update`、RPC (CBOR)、MCP、`one-uninstall --system --purge` 全部通过。
  - **关键实测发现（多用户 Linux `--system` 权限边界 — 已在第二轮修复并复测闭环）**：初测中 `root` 未指定 `ONE_MORE_FFMPEG_HOME` 直接执行 `one-install --system` 时，默认 `data_root` 落在 `/root/.local/share/onemoreffmpeg`（openEuler 默认 `/root` 权限为 `0550 root:root`、`/root/.local` 为 `0750 root:root`），导致 `/usr/local/bin/ffmpeg` shim 对非 root 普通用户（`omf_nosudo`）报 `Permission denied`。
    - **已落地修复（详见第 6 节复测）**：POSIX `--system` 默认 `data_root` 已调整至 `/usr/local/share/onemoreffmpeg`（`ONE_MORE_FFMPEG_HOME` 仍优先覆盖），发布链路（`data_root`、`apps`、目标安装目录、`bin` 与二进制）自动设为 `0755`，私有元数据目录（`tmp`/`journal`/`quarantine`/`backups`）保持 `0750`，`/root` 保持 `0550` 不触碰。
  - 测试结束后已彻底清理 `omf_nosudo`、`omf_sudo`、`/etc/sudoers.d/omf_sudo` 与 `/usr/local/bin/one-more-ffmpeg-bin`，虚拟机已恢复初始干净状态。

---

## 6. 第二轮复测与回归验证（2026-12-21）

针对初测发现的 Linux `--system` 跨用户权限问题，以及 RPC/MCP 视图、`where` 表达式、`--output-format` 与 `--compact` 区分、严格 Shell 探测与零 Token 透传，在 `euler-22-os-amd64`（VMID `102`，`192.168.1.114`）上部署新构建的 Linux 二进制进行了完整复测与回归。

### 6.1 部署与复测执行命令清单（已脱敏）

```bash
# 0) 本地交叉编译并压缩后通过 SSH 跳板上传至 /tmp/omf.xz.part{0,1}，在 VM 上合并校验
cat /tmp/omf.xz.part0 /tmp/omf.xz.part1 > /tmp/omf.xz
rm -f /tmp/omf.xz.part0 /tmp/omf.xz.part1
xz -t /tmp/omf.xz
xz -dc /tmp/omf.xz > /usr/local/bin/one-more-ffmpeg
chmod 0755 /usr/local/bin/one-more-ffmpeg
rm -f /tmp/omf.xz
sha256sum /usr/local/bin/one-more-ffmpeg
/usr/local/bin/one-more-ffmpeg version

# 1) 创建无 sudo 普通用户并检查 /root 初始权限
id omf_nosudo >/dev/null 2>&1 || useradd -m -s /bin/bash omf_nosudo
stat -c '%a %U:%G %n' /root

# 2) root 执行系统级安装并核查 FHS 目录与权限边界
/usr/local/bin/one-more-ffmpeg one-install --system --output-format json
stat -c '%a %U:%G %n' /root /usr/local/share/onemoreffmpeg /usr/local/share/onemoreffmpeg/apps /usr/local/share/onemoreffmpeg/journal
ls -la /usr/local/bin/ffmpeg /usr/local/bin/ffprobe /etc/profile.d/onemoreffmpeg.sh
cat /usr/local/bin/ffmpeg
stat -c '%a %U:%G %n' /usr/local/share/onemoreffmpeg/current \
  /usr/local/share/onemoreffmpeg/apps/official/latest/98928cff357eed0a \
  /usr/local/share/onemoreffmpeg/apps/official/latest/98928cff357eed0a/bin \
  /usr/local/share/onemoreffmpeg/apps/official/latest/98928cff357eed0a/bin/ffmpeg

# 3) 切换为无 sudo 用户 omf_nosudo 执行跨用户验证
su - omf_nosudo -c '
/usr/local/bin/ffmpeg -version | head -n 2
/usr/local/bin/one-more-ffmpeg detect --output-format json --detail standard
/usr/local/bin/one-more-ffmpeg validate --output-format json
/usr/local/bin/one-more-ffmpeg capabilities --only encoders --output-format json --limit 5
/usr/local/bin/one-more-ffmpeg preflight --codecs libx264 --output-format json
'

# 4) omf_nosudo 下验证 Connect-RPC v2 (UDS) 与 MCP stdio + 回归项
#    - serve --listen unix:///tmp/omf-vm-test.sock
#    - --rpc-codec json / cbor × --output-format json / ndjson / cbor / cbor-seq
#    - client ping, client call capabilities.list / detect (含合法与非法 where)
#    - client exec --stream -- capabilities --only encoders --limit 3 (ndjson / cbor-seq)
#    - --where 传入 client 时拒绝并返回 OMF-E7001
#    - mcp serve: initialize, tools/list (7 个工具), 全部 7 个 tools/call + where + 非法 where (OMF-E1001)
#    - --output-format json 与 --compact 组合、--help 文案核查
#    - completion sh (OMF-E7005)、bash -c completion detect (bash)
#    - 注入无效 GITHUB_TOKEN / GH_TOKEN 后执行 update --check --output-format json
su - omf_nosudo -c 'python3 /tmp/omf_retest2.py'
su - omf_nosudo -c 'python3 /tmp/omf_retest3.py'

# 5) root 执行系统级彻底卸载并清理全部测试产物
/usr/local/bin/one-more-ffmpeg one-uninstall --system --purge --output-format json
ls -la /usr/local/bin/ffmpeg /usr/local/bin/ffprobe /etc/profile.d/onemoreffmpeg.sh /usr/local/share/onemoreffmpeg
userdel -r omf_nosudo
rm -rf /usr/local/share/onemoreffmpeg /usr/local/bin/one-more-ffmpeg /tmp/omf*
stat -c '%a %U:%G %n' /root
```

### 6.2 复测发现与闭环结果

- **VM 复测中新捕获并即时修复的缺陷**：初版 `writeClientJSONOrCBOR` 仅处理 `--output-format cbor`，未覆盖 `client call` / `client ping` 的 `--output-format cbor-seq`（导致返回 `{` 开头的 JSON）。在 `internal/cli/client.go` 中扩展 `cbor-seq` 路由并让 `emitRawJSON` 复用 `writeClientJSONOrCBOR` 后重新交叉编译（SHA-256 `2e1bc1c2...`）上传复测，全部 `cbor` / `cbor-seq` 视图均输出合法 RFC 8949 / RFC 8742 二进制流（首字节 `0xa4`/`0xa5`/`0xaa`）。
- **Linux `--system` 跨用户复测（全部通过）**：
  - `root` 执行 `one-install --system` 落盘至 `/usr/local/share/onemoreffmpeg/apps/official/latest/98928cff357eed0a`，`/root` 保持 `550 root:root` 未被修改；发布目录与 `ffmpeg` 二进制均为 `755 root:root`，`journal` 保持 `750 root:root`。
  - `omf_nosudo`（`uid=1001`，无 `sudo`）直接运行 `/usr/local/bin/ffmpeg -version`、`detect`（`status=healthy`）、`validate`（`healthy`, `check_count=9`）、`capabilities`（`total=233`）、`preflight --codecs libx264`（`supported`）全部 `rc=0`。
- **Connect-RPC v2（Linux UDS）与 MCP 复测（全部通过）**：
  - `--rpc-codec json` 与 `--rpc-codec cbor` 两种线上编解码下，`ping`（JSON/CBOR）、`capabilities.list`（JSON + `where`、NDJSON + `where`、CBOR-Seq + `where`）、`detect`（CBOR + `where`）、`exec --stream`（NDJSON 与 CBOR-Seq）全部通过。
  - 非法 RPC `where` 返回 `exit_code=1` 且错误码 `OMF-E1001`；CLI 侧对 `client` 传 `--where` 拒绝并返回 `OMF-E7001`。
  - MCP `mcp serve` 完成 `initialize`、`tools/list`（7 个只读工具）及全部 7 个工具实测（`ffmpeg_detect`、`ffmpeg_doctor`、`ffmpeg_hardware_profile`、`ffmpeg_capabilities_list`、`ffmpeg_capabilities_topic`、`ffmpeg_capabilities_check_args`、`ffmpeg_preflight`），非法 `where` 返回 `OMF-E1001`。
- **回归项与本地全量测试（全部通过）**：
  - VM 回归：`--output-format json --compact` 输出单行紧凑 JSON；`completion sh` 拒绝返回 `OMF-E7005`（`rc=2`）；`bash` 探测正常；注入无效 `GITHUB_TOKEN`/`GH_TOKEN` 后 `update --check` 仍返回 `ok=true`（零透传）。
  - 系统卸载与清理：`one-uninstall --system --purge` 干净移除 `/usr/local/bin/{ffmpeg,ffprobe}`、`/etc/profile.d/onemoreffmpeg.sh` 与安装目录；测试用户 `omf_nosudo` 及 `/tmp/omf*` 已彻底清理，`/root` 保持 `550`。
  - 本地全量回归：`go test -count=1 ./internal/... ./cmd/...` 全部 48 个包 **100% PASS**；`golangci-lint run ./...` **0 issues**。
