# 自建产物服务器配置（httpd / nginx / Caddy）

> **文档定位**：静态产物服务器最小配置参考 · **规范依据**：[`CUSTOM_URL_SPEC.md`](../reference/CUSTOM_URL_SPEC.md)

本目录提供三款主流静态文件服务器的最小配置，用于托管符合自定义 URL 目录规范的 FFmpeg 产物目录。

## 1. 共同配置原则

1. **仅提供静态文件**：无需任何脚本、rewrite 或自定义 JSON 接口；
2. **关闭目录列表**：客户端依据 `snapshots/latest.txt` 与固定命名规则推导路径，不依赖目录浏览；
3. **不可变产物**：已发布的稳定版与快照不得覆写，修复请发布新版本号或新时间戳。

## 2. 配置对比与文件清单

| 服务器 | 配置文件 | 关键指令 | 关闭目录列表表现 | 官方参考 |
|---|---|---|---|---|
| **nginx** | `nginx.conf`（附 `nginx.repo`） | `autoindex off;` + `try_files` | 目录返回 `403` | [ngx_http_autoindex_module](https://nginx.org/en/docs/http/ngx_http_autoindex_module.html) |
| **Apache httpd** | `httpd.conf` | `Options -Indexes` + `AllowOverride None` | 目录返回 `404` | [Apache Core Options](https://httpd.apache.org/docs/2.4/mod/core.html#options) |
| **Caddy** | `Caddyfile` | `file_server`（不带 `browse`） | 目录返回 `404` | [Caddy file_server](https://caddyserver.com/docs/caddyfile/directives/file_server) |

## 3. 实测验证要点（AlmaLinux 9.9 x86_64）

- 在 nginx 1.30.7 / httpd 2.4.71 / Caddy 2.11.9 上分别监听 `18080`–`18082` 验证：`GET /ffmpeg/snapshots/latest.txt` 与 `checksum.sha256` 返回 `200`，目录请求返回 `403`/`404`；
- `resolve --provider <id> --target linux64`（含稳定版 `--release-line 8.1.0`）与 `download --release <pin.json>` 均通过 SHA-256 校验并原子落盘。
