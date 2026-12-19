# release-version-action（GitHub Action）

[![GitHub 访问](https://visitor-badge.laobi.icu/badge?page_id=github/dtapps/release-version-action)](https://github.com/dtapps/release-version-action) [![GitHub 最新版本](https://img.shields.io/github/v/release/dtapps/release-version-action?style=flat)](https://github.com/dtapps/release-version-action/releases) [![GitHub 距离上次发布](https://img.shields.io/github/release-date/dtapps/release-version-action)](https://github.com/dtapps/release-version-action) [![GHCR 拉取次数](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fghcr-badge.elias.eu.org%2Fapi%2Fdtapps%2Frelease-version-action%2Frelease-version-action&query=downloadCount&label=ghcr%20pulls&logo=docker&logoColor=white&color=2496ed)](https://github.com/dtapps/release-version-action/pkgs/container/release-version-action) [![GitHub Release 下载数](https://img.shields.io/github/downloads/dtapps/release-version-action/total?logo=github&color=blue)](https://github.com/dtapps/release-version-action/releases) [![GitHub 仓库年龄](https://img.shields.io/github/created-at/dtapps/release-version-action)](https://github.com/dtapps/release-version-action) [![Go 版本](https://img.shields.io/github/go-mod/go-version/dtapps/release-version-action?style=flat)](https://go.dev/) [![许可证](https://img.shields.io/github/license/dtapps/release-version-action?style=flat)](LICENSE)

在 GitHub Actions 中解析发版版本号、推导 nightly 版本，并校验版本号与 Git Tag。参数通过 `with` 传递，输出通过步骤 `outputs` 传递。

## 功能

- 解析正式版和 `rc`、`beta`、`alpha`、`nightly` 预发布版本
- 空版本号按 `default_nightly` 推导 nightly 或生成 `vYYYYMMDDHHmmss` 时间戳版本号（默认时间戳）
- 根据最近正式版 Tag 或指定基版本推导 nightly
- `parse-prefix` / `validate-prefix` 模式支持「名称-版本」形式（如 `lib-v1.2.3`），nightly 推导与新旧比较只看同前缀 Tag
- 校验重复 Tag、正式版新旧关系，可选允许同日重跑 nightly
- 输出版本号、渠道、打包版本和提交信息
- 不创建、删除或移动 Release / Git Tag
- 免构建：Composite Action 运行时按平台（linux / darwin / windows）自动下载对应 Release 归档里的静态二进制

## 快速开始

```yaml
name: Resolve version

on:
  workflow_dispatch:

permissions:
  contents: read

jobs:
  resolve:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0

      - name: 解析版本号
        id: version
        uses: dtapps/release-version-action@main
        with:
          mode: parse
          version: '1.2.3-rc.1'

      - name: 使用输出版本
        env:
          VERSION_TAG: ${{ steps.version.outputs.tag }}
        run: printf '%s\n' "$VERSION_TAG"
```

生产环境建议将 `@main` 替换为已验证的版本 Tag 或 commit SHA。

## 输入

GitHub Actions 会将 `with` 参数转换为 `INPUT_*` 环境变量。布尔值使用 `true` / `false`。

| 参数                     | 类型    | 默认值              | 说明                                                                                                                                                                                                                                           |
|--------------------------|---------|---------------------|------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `cli_version`            | string  | `latest`            | 要执行的 CLI 版本，填 Release tag（如 `v1.2.3`）；`latest` 表示最新正式版                                                                                                                                                                      |
| `mode`                   | string  | 无，必填            | `parse` / `parse-prefix` / `validate` / `validate-prefix`                                                                                                                                                                                      |
| `version`                | string  | 自动生成            | 待解析或校验的版本号；为空或全是空白时：`default_nightly: false`（默认）按本地时区生成 `vYYYYMMDDHHmmss`（如 `v20260407144938`）；`default_nightly: true` 推导 nightly（等价于显式传 `nightly`）。前缀模式（`*-prefix`）不接受空版本，直接报错 |
| `commit`                 | string  | `${{ github.sha }}` | 仅 `parse`：透传提交，只接受 40 位小写十六进制 SHA，非法值输出空字符串                                                                                                                                                                         |
| `default_nightly`        | boolean | `false`             | 仅影响空版本：为 `true` 时空版本等价于显式设置 `version: nightly`；版本号非空时原样解析，不受该开关影响                                                                                                                                        |
| `nightly_base_version`   | string  | `""`                | nightly 基版本 `X.Y.Z`；设置后不再读取 Git Tag，并在补丁号上加一                                                                                                                                                                               |
| `nightly_date`           | string  | `""`                | 覆盖 nightly 日期，格式 `YYYYMMDD`；否则取 `nightly.YYYYMMDD` 中的日期，再回退到当天                                                                                                                                                           |
| `nightly_fallback`       | string  | `zero`              | 找不到正式版 Tag 时的策略，见下文                                                                                                                                                                                                              |
| `fetch_tags`             | boolean | `true`              | 是否尽力执行 `git fetch --tags --quiet --force`；失败只告警，继续使用本地 Tag                                                                                                                                                                  |
| `allow_existing_nightly` | boolean | `false`             | 校验时是否允许同名 nightly Tag 已存在；对其他渠道无效                                                                                                                                                                                          |
| `config_file`            | string  | `""`                | 配置文件路径，只支持 `.yml` / `.yaml`；未传入时依次读取 `.github/release-version.yml`、`.github/release-version.yaml`；文件不存在时按默认值继续，存在但内容非法时失败                                                                          |

布尔值使用 Go 的 `strconv.ParseBool` 规则，常见写法为 `true` / `false`。

### 配置文件

- 不传 `config_file` 时，依次探测 `.github/release-version.yml`、`.github/release-version.yaml`，使用第一个存在的文件。
- 传了 `config_file` 时只读取该路径，且扩展名必须是 `.yml` 或 `.yaml`，否则直接报错。
- 探测或指定路径的文件不存在时**不报错**，继续使用默认值——配置文件不是必需的。
- 文件存在但内容非法（未知键、无法解析的行）时直接失败。

配置优先级（从高到低，逐级覆盖）：`with` 参数 > 配置文件 `mode` 分段（`parse:` / `validate:`）> 配置文件全局段 > 内置默认值。前缀模式沿用同名分段：`parse-prefix` 读 `parse:`，`validate-prefix` 读 `validate:`。

配置文件支持的键与 `with` 参数一致：`version`、`commit`、`default_nightly`、`nightly_base_version`、`nightly_date`、`nightly_fallback`、`fetch_tags`、`allow_existing_nightly`。`mode` 不能在配置文件中设置；Git 仓库路径由 `actions/checkout` 检出位置（`GITHUB_WORKSPACE`）决定，不支持 `workspace` 键。布尔值和 `nightly_fallback` 的取值校验与 `with` 参数相同。仓库根目录提供了三个示例：`release-version.example.yml`（全量参数）、`release-version.nightly.example.yml`（定时 nightly）、`release-version.timestamp.example.yml`（空版本时间戳）。

```yaml
# .github/release-version.yml
default_nightly: true
fetch_tags: true

parse:
  fetch_tags: true

validate:
  allow_existing_nightly: true
```

### nightly_fallback

仅在未设置 `nightly_base_version`，且仓库找不到严格匹配 `vX.Y.Z` / `VX.Y.Z` 的正式版 Tag 时生效。

| 值                   | 行为                                                                                       |
|----------------------|--------------------------------------------------------------------------------------------|
| `zero`               | 从 `0.0.0` 开始，补丁号加一，生成 `v0.0.1-nightly.YYYYMMDD`                                |
| `prerelease`         | 取数值最大的预发布版本核心，不增加补丁号；没有预发布 Tag 时回退到 `zero`                   |
| `prerelease_bump`    | 取数值最大的预发布版本核心，并增加补丁号；没有预发布 Tag 时回退到 `zero`                   |
| `prerelease_or_zero` | 优先取数值最大的预发布版本核心且不增加补丁号；没有预发布 Tag 时使用 `0.0.0` 且不增加补丁号 |
| `error`              | 直接失败，避免缺少基准时生成错误的 nightly 版本                                            |

## 版本号规则

- 删除输入中的所有空白字符；删除后为空时：`default_nightly: false`（默认）按本地时区生成 `vYYYYMMDDHHmmss`，`default_nightly: true` 推导 nightly。
- `default_nightly` 只影响空版本；版本号非空时原样解析，不受该开关影响。
- 只允许字母、数字以及 `.`、`_`、`+`、`-`。
- 输入不以 `v` 或 `V` 开头时补充小写 `v`；已有大写 `V` 会保留。
- 根据末尾的 `-rc`、`-beta`、`-alpha`、`-nightly` 识别渠道，大小写不敏感。
- 未命中上述后缀的版本按正式版处理，例如 `v1.2.3-hotfix` 的 `channel` 为 `stable`。
- 这是兼容现有发布脚本的白名单规则，不是严格的 SemVer 校验器。

| 输入                      | 输出 Tag                  | prerelease | channel    |
|---------------------------|---------------------------|------------|------------|
| 空或全是空白              | 见 `default_nightly` 说明 | 视开关而定 | 视开关而定 |
| `1.2.3`                   | `v1.2.3`                  | `false`    | `stable`   |
| `V1.2.3-RC.1`             | `V1.2.3-RC.1`             | `true`     | `rc`       |
| `v1.2.3-beta.2`           | `v1.2.3-beta.2`           | `true`     | `beta`     |
| `v1.2.3-alpha.1.2`        | `v1.2.3-alpha.1.2`        | `true`     | `alpha`    |
| `v1.2.3-nightly.20261128` | `v1.2.3-nightly.20261128` | `true`     | `nightly`  |
| `v1.2.3-hotfix`           | `v1.2.3-hotfix`           | `false`    | `stable`   |
| `nightly`                 | 自动推导                  | `true`     | `nightly`  |
| `nightly.20261128`        | 使用指定日期自动推导      | `true`     | `nightly`  |

普通版本解析不需要 Git 仓库。只有输入为 `nightly` / `nightly.YYYYMMDD` 且未设置 `nightly_base_version` 时才需要读取 Tag。未指定 nightly 日期时，优先使用 `TZ`，其次使用运行环境本地时区，均不可用时回退 UTC。

## parse-prefix 模式

`parse-prefix` 与 `parse` 的逻辑、输出规则一致，额外支持带名称前缀的「名称-版本」形式版本号，用于子项目 / monorepo 场景。`version` 为空直接报错，不会生成时间戳或 `nightly`。

### 版本号规则

1. 删除输入中的所有空白字符。
2. 输入必须能拆成「名称-版本」两部分：名称在前，版本部分为 `[vV]X.Y.Z` 或 `X.Y.Z`（至少两段数字），可带 `-rc.1` / `+build` 等后缀；名称只允许字母、数字以及 `.`、`_`、`+`、`-`。
3. 版本部分不以 `v` / `V` 开头时补充小写 `v`；已有大写 `V` 会保留。
4. 预发布渠道识别与 `parse` 相同。
5. 输入为 `名称-nightly` / `名称-nightly.YYYYMMDD` 时按 `parse` 的 nightly 规则推导，但基版本只从同前缀（`名称-vX.Y.Z`）的 Tag 中查找，产出的 Tag 也带上前缀。
6. `nightly_base_version` 仍传裸版本 `X.Y.Z`，与前缀无关。

| 输入                   | 输出 Tag                  | prerelease | channel   | name     |
|------------------------|---------------------------|------------|-----------|----------|
| `lib-v1.2.3`           | `lib-v1.2.3`              | `false`    | `stable`  | `lib`    |
| `lib-1.2.3`            | `lib-v1.2.3`              | `false`    | `stable`  | `lib`    |
| `lib-V1.2.3`           | `lib-V1.2.3`              | `false`    | `stable`  | `lib`    |
| `lib-1.2.3-rc.1`       | `lib-v1.2.3-rc.1`         | `true`     | `rc`      | `lib`    |
| `my-app-v1.2.3`        | `my-app-v1.2.3`           | `false`    | `stable`  | `my-app` |
| `lib-nightly`          | 自动推导（只看 `lib-v*`） | `true`     | `nightly` | `lib`    |
| `lib-nightly.20261128` | 指定日期自动推导          | `true`     | `nightly` | `lib`    |

`tag` 输出保留完整的前缀 Tag；`version` / `version_base` / `version_pkg` 只含版本部分（去掉名称与 `v` 前缀）。nightly 推导、正式版新旧比较的范围都被限定在同前缀 Tag 内：例如仓库同时有 `lib-v1.2.3` 和 `app-v5.0.0`，`lib-nightly` 推导出的基版本是 `1.2.4`，不受 `app-v5.0.0` 影响。

## 输出

通过 `${{ steps.<step-id>.outputs.<output-name> }}` 读取。

所有模式都会在开始执行前把解析后的输入参数打印到标准错误输出（含 `config_file` 及其加载状态），便于核对 `with` 注入的配置；标准输出只用于解析或校验结果。空版本会显示为解析后的默认值（时间戳或 `nightly`）。

### parse

| 输出           | 说明                                                          |
|----------------|---------------------------------------------------------------|
| `tag`          | 归一化后的 Git Tag / Release 版本号                           |
| `version`      | 去掉 `v` / `V` 前缀的版本号                                   |
| `prerelease`   | `true` / `false`                                              |
| `version_type` | `正式版` / `预发布`                                           |
| `channel`      | `stable` / `rc` / `beta` / `alpha` / `nightly`                |
| `version_base` | 三段数字打包基版本                                            |
| `version_pkg`  | 将 `-` 替换为 `~` 的打包版本                                  |
| `pre_note`     | 人类可读的版本摘要                                            |
| `commit`       | 上游 `commit` 输入；只接受 40 位小写十六进制 SHA，否则为 `""` |
| `head_commit`  | 当前 `HEAD` 的完整提交 SHA；工作区可读取 Git HEAD 时输出      |
| `commit_full`  | 同 `head_commit`                                              |
| `commit_short` | 当前 `HEAD` 的短提交 SHA；工作区可读取 Git HEAD 时输出        |
| `nightly_base` | 仅自动推导 nightly 时输出，表示加一后的基版本                 |
| `name`         | 仅 `parse-prefix`：名称前缀，例如 `lib-v1.2.3` 输出 `lib`     |

其余字段在 `parse-prefix` 模式下含义一致，只是取值基于拆分后的版本部分。

### validate

仅在校验通过时输出。

| 输出            | 说明                                                |
|-----------------|-----------------------------------------------------|
| `validated`     | 固定为 `true`                                       |
| `tag`           | 归一化后的 Tag                                      |
| `prerelease`    | `true` / `false`                                    |
| `tag_exists`    | 同名 Tag 是否存在；允许覆盖的 nightly 场景为 `true` |
| `latest_stable` | 数值最大的严格正式版 Tag；没有时为 `""`             |
| `tag_commit`    | 同名 Tag 指向的完整提交 SHA；Tag 不存在时为 `""`    |
| `head_commit`   | 当前 `HEAD` 的完整提交 SHA                          |

`validate-prefix` 与 `validate` 的校验规则、输出一致，但输入必须是「名称-版本」形式（如 `lib-v1.2.3`），重复 Tag 检测与正式版新旧比较都只看同前缀 Tag：`lib-v9.9.9` 只与 `lib-vX.Y.Z` 比较，`app-v*` 等其他前缀的 Tag 不参与。校验输出不带 `name`，前缀已包含在 `tag` 中。

## 配置示例

### 解析并校验正式版

```yaml
permissions:
  contents: read

steps:
  - uses: actions/checkout@v4
    with:
      fetch-depth: 0

  - name: 解析版本号
    id: resolve
    uses: dtapps/release-version-action@main
    with:
      mode: parse
      version: '1.2.3'
      fetch_tags: false

  - name: 校验版本号与 Tag
    id: validate
    uses: dtapps/release-version-action@main
    with:
      mode: validate
      version: ${{ steps.resolve.outputs.tag }}
      fetch_tags: true
```

### 空版本自动生成时间戳版本号

`version` 未设置或传入空值时，`parse` 默认按本地时区生成 `vYYYYMMDDHHmmss`；设置 `default_nightly: true` 可改为推导 nightly。后续 `validate` 必须使用 `parse` 输出的 `tag`，不要在校验阶段继续留空。

```yaml
- name: 解析版本号
  id: resolve
  uses: dtapps/release-version-action@main
  with:
    mode: parse
    version: ${{ inputs.version }}
    fetch_tags: false

- name: 校验版本号与 Tag
  id: validate
  uses: dtapps/release-version-action@main
  with:
    mode: validate
    version: ${{ steps.resolve.outputs.tag }}
    fetch_tags: true
```

例如本地时间为 `2026-04-07 14:49:38` 时，`steps.resolve.outputs.tag` 为 `v20260407144938`。

### 显式 nightly

需要推导 nightly 时，可在 `parse` 阶段显式设置 `version: nightly`；或对定时流程设置 `default_nightly: true`，让空版本自动走 nightly。

```yaml
- name: 解析 nightly
  id: resolve
  uses: dtapps/release-version-action@main
  with:
    mode: parse
    version: nightly
    fetch_tags: true
    nightly_fallback: error

- name: 校验 nightly
  id: validate
  uses: dtapps/release-version-action@main
  with:
    mode: validate
    version: ${{ steps.resolve.outputs.tag }}
    fetch_tags: true
    allow_existing_nightly: true
```

`nightly_fallback: error` 表示没有严格正式版 Tag 时拒绝推导 nightly。`allow_existing_nightly: true` 仅允许校验通过。Action 本身不会删除或重建 Release / Tag。

### 固定 nightly 基版本和日期

```yaml
- name: 解析固定 nightly
  id: resolve
  uses: dtapps/release-version-action@main
  with:
    mode: parse
    version: nightly
    nightly_base_version: '1.2.9'
    nightly_date: '20261128'
    fetch_tags: false
```

输出为 `v1.2.10-nightly.20261128`，`nightly_base` 为 `1.2.10`。

### 解析并校验带前缀的子项目版本号

```yaml
- name: 解析子项目版本号
  id: resolve
  uses: dtapps/release-version-action@main
  with:
    mode: parse-prefix
    version: lib-nightly
    fetch_tags: true

- name: 校验子项目版本号与 Tag
  id: validate
  uses: dtapps/release-version-action@main
  with:
    mode: validate-prefix
    version: ${{ steps.resolve.outputs.tag }}
    fetch_tags: true
```

仓库同时存在 `lib-v1.2.3` 和 `app-v5.0.0` 时，`lib-nightly` 推导出 `lib-v1.2.4-nightly.YYYYMMDD`，`name` 输出 `lib`；`validate-prefix` 的重复 Tag 与新旧比较也只看 `lib-*`。

## 校验规则

- 同名正式版、`rc`、`beta`、`alpha` Tag 已存在时失败。
- 同名 nightly Tag 已存在时，只有 `allow_existing_nightly: true` 才通过。
- 正式版按 major / minor / patch 数值比较，不使用字符串排序。
- “最近正式版”只认严格的 `vX.Y.Z` / `VX.Y.Z` Tag，忽略预发布、四段版本和格式不完整的历史 Tag。
- 预发布版本不与正式版比较新旧。
- 自动生成的时间戳版本按正式版处理；它不是严格的 `vX.Y.Z`，因此不与最近正式版做新旧比较。
- 参数非法、Git 命令失败、Tag 重复或正式版版本过旧都会以非零退出码结束。

## 权限与排障

- 声明 `permissions: contents: read`，不要授予不必要的写权限。
- `version` 为空或全是空白时默认生成 `vYYYYMMDDHHmmss`；只有 `default_nightly: true` 或显式传 `version: nightly` 才会推导 nightly。若报“找不到任何正式版 tag，推不出 nightly 版本号”，说明推导 nightly 时仓库没有严格正式版 Tag。校验步骤应传 `parse` 输出的 `tag`，不要留空，否则会再次走空版本逻辑。
- 自动推导 nightly 和 `validate` 需要 Git 仓库。建议先使用 `actions/checkout@v4`，并设置 `fetch-depth: 0`。
- `fetch_tags: true` 会复用检出仓库的 Git 凭据拉取远端 Tag；离线场景可设置为 `false`。
- 拉取 Tag 失败只告警并继续使用本地 Tag；需要完整基准时应检查凭据、远端访问和本地 Tag。
- `nightly_base_version` 设置后不再读取 Tag，适合无 Git 仓库的纯解析场景。
- Action 不会修改 Release / Tag，发布或覆盖操作由后续步骤负责。

## 本地开发

需要 Go 1.27.4 及以上版本。

```bash
go build -o release-version-action .
go test ./...
```

Composite Action 会在运行步骤里把 `with` 参数注入为 `INPUT_<参数名大写>` 环境变量（与 Docker Action 的规则一致），并将步骤输出写入 `GITHUB_OUTPUT` 指定的文件。本地运行时可模拟这两个变量，同时设置 `GITHUB_WORKSPACE` 指向 Git 仓库。

本地解析带前缀的版本号：

```bash
INPUT_MODE=parse-prefix \
INPUT_VERSION=lib-v1.2.3 \
  ./release-version-action
```

### 作为 Go 库使用

核心版本号解析与校验逻辑已抽取到 `pkg/version`，该包不读取 `INPUT_*` 环境变量或配置文件，可直接被其他 Go 程序引用：

```go
import (
	"os"

	"github.com/dtapps/release-version-action/pkg/version"
)

// 解析普通版本，不需要 Git 仓库
resolved, err := version.ResolveVersion("v1.2.3-rc.1", version.ResolveOptions{}, nil)

// 解析带名称前缀的版本号（如 monorepo 子项目 tag）
prefixed, err := version.ResolveVersionPrefixed("lib-v1.2.3", version.ResolveOptions{}, nil)

// 在 Git 仓库中校验版本与 Tag
repo := version.NewGitRepository("/path/to/repository")
result, err := version.ValidateVersion("v1.2.4", version.ValidateOptions{
	FetchTags: true,
}, repo, os.Stderr)
```

- `ResolveVersion`：归一化版本号、识别渠道、推导 nightly；输入为空时按本地时区生成时间戳版本。
- `ResolveVersionPrefixed`：解析「名称-版本」形式（如 `lib-v1.2.3`、`lib-nightly`）；nightly 推导只看同前缀 Tag，输入为空时直接报错。
- `ValidateVersion`：校验重复 Tag 与正式版新旧关系。传入裸 `nightly` 会失败，需先解析出具体 Tag；`ValidateOptions.Prefixed` 为 `true` 时按前缀规则校验。
- `NewGitRepository`：基于本地 `git` 命令的 `Repository` 实现；也可自行实现 `Repository` / `TagReader` 接口接入其他数据源。
- `IsNightlyKeyword`：判断输入是否为 `nightly` / `nightly.YYYYMMDD`。
- `IsPrefixedNightlyKeyword`：判断输入是否为 `lib-nightly` / `lib-nightly.YYYYMMDD` 形式。
- `LocalLocation` / `FormatTimestampVersion`：时区与时间戳版本工具。
- `ParseCreatedAt` / `DisplayTime`：解析时间并按指定时区格式化为日期。

`parse` / `parse-prefix` / `validate` / `validate-prefix` 模式判定、`INPUT_*` 环境变量、配置文件读取和 `GITHUB_OUTPUT` 输出属于 Action 外壳，仍保留在 `main` 包。

## 许可证

MIT License

## Star 走势

[![Star 走势](https://api.star-history.com/chart?repos=dtapps/release-version-action&type=date&legend=top-left)](https://www.star-history.com/?repos=dtapps%2Fskills&type=date&legend=top-left)

## 下载量统计图

[![下载量统计图](https://release-monitor.com/chart/dtapps/release-version-action.svg?stable=5)](https://release-monitor.com/#/dtapps/release-version-action)
