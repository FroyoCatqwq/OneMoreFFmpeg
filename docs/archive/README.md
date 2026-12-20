# 历史与归档文档

> **说明**：本区统一收录已退役或冻结的历史契约规范与早期版本变更日志，仅供版本迁移对照与审计溯源。
> 当前开发与集成请统一以 [`文档中心`](../README.md) 中的 `v1.4` 现行规范（契约 v2）为准。

## 1. 已退役契约与历史架构决策（归档）

| 文档 | 适用阶段 | 说明 |
|---|---|---|
| [`v1 CLI Schema 契约（归档）`](../reference/archive/CLI_SCHEMA_V1.md) | `v0.x` – `v1.3.x` | 旧版 `--json`（`onemoreffmpeg.result/v1` / `onemoreffmpeg.error/v1`）输出规范；已于 `v1.4.0-pre4` 移除 |
| [`v1 契约 Schema 规范（归档）`](../reference/schemas/CONTRACT_SCHEMA.md) | `v1.0` – `v1.3.x` | 旧版 v1 JSON Schema 文本说明；现行 v2 强类型 Schema 见 [`reference/schemas/README.md`](../reference/schemas/README.md) |
| [`ADR-0001 渠道锁定与 Nonfree（归档）`](../development/adr/0001-provider-pin-and-nonfree.md) | `v1.0` – `v1.3.x` | 早期渠道锁定与 Nonfree 策略决策记录；现行渠道规范见 [`PROVIDERS.md`](../reference/PROVIDERS.md) |
| [`ADR-0004 模块化架构重构（归档）`](../development/adr/0004-modular-architecture.md) | `v1.1` → `v1.2` | 早期扁平布局重构决策记录；现行 `v1.4` 架构以 [`ARCHITECTURE.md`](../development/ARCHITECTURE.md) 为准 |

## 2. 历史版本变更日志

### 早期稳定版系列

| 版本系列 | 覆盖范围 | 归档入口 |
|---|---|---|
| **1.2.x** | `v1.2.0` – `v1.2.14` | [`stable/1.2/CHANGELOG.md`](../releases/stable/1.2/CHANGELOG.md) |
| **1.1.x** | `v1.1.0` – `v1.1.2` | [`stable/1.1/CHANGELOG.md`](../releases/stable/1.1/CHANGELOG.md) |
| **1.0.x** | `v1.0.0` – `v1.0.3` | [`stable/1.0/CHANGELOG.md`](../releases/stable/1.0/CHANGELOG.md) |

### 早期预览版系列

| 版本系列 | 覆盖范围 | 归档入口 |
|---|---|---|
| **1.3.x 预览** | `v1.3.0-pre1` – `v1.3.1-pre2` | [`prerelease/1.3/CHANGELOG.md`](../releases/prerelease/1.3/CHANGELOG.md) |
| **1.2.x 预览** | `v1.2.14-pre1` – `v1.2.14-pre2` | [`prerelease/1.2/CHANGELOG.md`](../releases/prerelease/1.2/CHANGELOG.md) |
| **1.1.x 预览** | `v1.1.2-pre1` – `v1.1.2-pre4` | [`prerelease/1.1/CHANGELOG.md`](../releases/prerelease/1.1/CHANGELOG.md) |
