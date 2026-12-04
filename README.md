<div align="center">

<a href="https://ccremote.chaosyn.com">
  <img src="docs/assets/ccr-banner.svg" alt="CCRemote — 本地编辑，远端运行 Claude Code" width="100%" />
</a>

<br />

<img src="docs/assets/ccr-icon.svg" alt="CCRemote Icon" width="36" height="36" align="absmiddle" /> &nbsp; **CCRemote (`ccr`)** — 本地编辑，远端运行 Claude Code · Local Edit, Remote Execution

[![Website](https://img.shields.io/badge/Website-ccremote.chaosyn.com-D97757?style=flat-square&labelColor=141413)](https://ccremote.chaosyn.com)
[![Go Version](https://img.shields.io/badge/Go-1.25%2B-5EA688?style=flat-square&logo=go&logoColor=white&labelColor=141413)](https://go.dev/)
[![Dependencies](https://img.shields.io/badge/Dependencies-Stdlib%20Only-E5B24C?style=flat-square&labelColor=141413)](#核心特性)
[![Sync](https://img.shields.io/badge/Sync-Mutagen%20two--way--safe-B64E2C?style=flat-square&labelColor=141413)](#同步与隔离边界)
[![Git Proxy](https://img.shields.io/badge/Git%20Proxy-SSH%20-R%20Zero%20Keys-6F95C4?style=flat-square&labelColor=141413)](#架构与原理)
[![License: MIT](https://img.shields.io/badge/License-MIT-D97757?style=flat-square&labelColor=141413)](LICENSE)

在本地用最顺手的编辑器改代码，把 **Claude Code 会话、构建打包与开发服务** 放到远端 Mac 或 Linux 上执行；代码与项目记忆实时双向同步，Git 密钥全程留在本机。

[项目官网](https://ccremote.chaosyn.com) · [快速开始](#快速开始) · [核心特性](#核心特性) · [架构与原理](#架构与原理) · [供应商模式](#供应商模式) · [CLI 命令参考](#cli-命令参考) · [同步与隔离边界](#同步与隔离边界)

</div>

---

## 为什么需要 CCRemote？

当同时开启多个 Claude Code 会话、构建工具和本地开发服务时，办公电脑的内存与磁盘很快会见底；但如果干脆 SSH 进远端终端写代码，又会遇到另外几件麻烦事：

- **本地资源见底**：十几个并发会话叠加编译和测试服务，办公机容易内存爆满甚至卡死。
- **跨机文件同步易踩坑**：普通同步脚本在本地与远端同时改同一文件时容易静默覆盖，还经常把 `node_modules` 或 `.git` 传坏。
- **共享远端机不敢放密钥**：多人共用一台 Mac mini 或开发机时，把个人 SSH 私钥、GitHub Token、GPG 签名或全局配置拷上去风险太高。

**CCRemote 的解法**：用纯 Go 1.25+ 标准库编译出单一静态二进制 `ccr`（同一份源码同时编出本机 CLI 与远端 `git` 替身），结合 **Mutagen `two-way-safe` 双路双向同步 + `ssh -R` 双反向隧道 + 每用户独立隔离根目录**，让本地专注编辑与凭证保管、远端专注承载 Claude Code 与重算力。

---

## 核心特性

- **Mutagen `two-way-safe` 双路实时同步（代码 + Claude 项目记忆）**
  - 项目代码实时双向同步，自动跳过 `.git`、`node_modules`、`dist`、`.next`、`target/` 等 26 类依赖与构建产物，并支持在项目根目录放 `.ccrignore` 追加忽略规则。
  - 项目级 Claude 记忆（`memory/`）按 Claude 的目录编码规则（如 `D:\dev\x` → `D--dev-x`）自动一一映射到远端工作区编码目录。
  - 两端同时改同一文件时**绝不静默覆盖**，冲突清晰列出，用 `ccr sync <项目> --resolve <路径> --keep local|remote` 精确裁决。
- **SSH 反向隧道 Git 替身（共享远端零 Git 凭证）**
  - `.git` 目录留在本机不参与同步。`ccr init` 会自动把同源码编出的远端替身上传到 `<remote_root>/bin/ccr` 并软链为 `bin/git`，会话期间置顶 `PATH`。
  - 远端 Claude Code 敲下的 `git` 命令，会经由每次会话随机生成的临时端口与一次性 `CCR_GIT_TOKEN`，通过 `ssh -R` 反向隧道回到本机真实仓库执行。SSH 密钥、`gh` 登录态和提交签名全程不离开本机。
- **每用户独立隔离工作区**
  - 每位用户拥有独立的 `<remote_root>`（默认 `~/ccr/<user>`），独占 `workspace/` 与 `CLAUDE_CONFIG_DIR`（`~/ccr/<user>/claude`），多人共用一台远端机器互不可见、配置互不打架。
- **三种可选供应商模式（`login` / `local` / `direct`）**
  - 默认 `login`：远端自己登录 Claude 账号，请求出口在远端。
  - `local`：拉起第二条 `ssh -R` 反向隧道，把远端 `ANTHROPIC_BASE_URL` 指回本机 Anthropic 兼容端点（支持 `--from-claude-settings` 一键抄写本机 `~/.claude/settings.json`），远端无需登录。
  - `direct`：远端直连指定 API 网关，直接注入环境变量与模型映射；内建 `ccr provider test` 从远端实测 `/v1/models` 验通。
- **开箱顺手的连接体验与排障工具链**
  - 支持 `user@host` 或 `~/.ssh/config` 已有别名（通过 `ssh -G` 自动展开 `ProxyJump`、`IdentityFile` 与 `UserKnownHostsFile`），首次连接核对主机指纹、指纹变更立即拦截，并可引导自助安装免密公钥。
  - 远端存在 `tmux` 时默认使用 `tmux new -A` 包裹会话，网络抖动断线后再敲 `ccr` 即可接回现场；配套 `ccr doctor` 一键全链路体检、`ccr tunnel` 前台保活重连、`ccr sessions import/export` 一次性会话搬家（自动改写 `cwd`）。

---

## 架构与原理

<img src="docs/assets/ccr-arch.svg" alt="CCRemote 系统架构图" width="100%" />

<details>
<summary>查看 Mermaid 文本版架构图</summary>

```mermaid
flowchart LR
    subgraph Local["本地开发机 (Windows / macOS / Linux)"]
        IDE["本地编辑器 + 项目代码"]
        GIT["真实 .git + SSH/GH 凭证"]
        CLI["ccr CLI + 本地 GitProxy (127.0.0.1)"]
        MEM["~/.claude/projects/<本地编码>/memory"]
        GW["本机 API 端点 (local 模式可选)"]
    end

    subgraph Link["同步与双反向隧道"]
        MTG["Mutagen two-way-safe<br/>代码 + 记忆双路同步"]
        GT["ssh -R Git 反向隧道<br/>随机端口 + 一次性 Token"]
        PT["ssh -R 供应商隧道<br/>local 模式按需开启"]
    end

    subgraph Remote["远端每用户隔离目录 ~/ccr/<user>/"]
        WS["workspace/<项目>/<br/>代码工作区 (无 .git)"]
        SHIM["bin/git -> ccr<br/>远端 Git 替身"]
        CC["claude/ (CLAUDE_CONFIG_DIR)<br/>tmux + Claude Code"]
    end

    IDE <--> MTG <--> WS
    MEM <--> MTG <--> CC
    SHIM --> GT --> CLI --> GIT
    CC --> SHIM
    CC -.-> PT -.-> GW
```

</details>

### 双端目录布局

远端每用户一个隔离根目录（默认 `~/ccr/<user>`）：

```text
~/ccr/<user>/
├── USER                       # 用户名标记文件
├── bin/
│   ├── ccr                    # 远端替身二进制（如 ccr-darwin-arm64）
│   └── git -> ccr             # PATH 首位软链，转发 git 回本机执行
├── claude/                    # 该用户独占的 CLAUDE_CONFIG_DIR
└── workspace/<项目名>/         # 代码工作区（与本地双向同步，无 .git）
```

本地状态与配置集中存放在 `~/.ccr/`，SSH 别名写入 `~/.ssh/config` 顶部受管区间：

```text
~/.ccr/
├── config.json                # 用户名、SSH 目标、远端根目录、供应商配置
├── projects.json              # 项目表（名称、本地路径、远端路径）
├── ssh_config                 # 受管 Host 块副本（方便排查）
└── known_hosts                # 首次指纹确认后记录的远端主机公钥
```

---

## 快速开始

### 1. 准备依赖

- **本机**：Go 1.25+（源码编译用）、系统 OpenSSH、`mutagen`
  - Windows：`winget install Mutagen.Mutagen`
  - macOS：`brew install mutagen-io/mutagen/mutagen`
- **远端（Mac / Linux）**：已开启 SSH、已安装 Claude Code；建议安装 `tmux`（macOS 可执行 `brew install tmux`）以便断线接回。

### 2. 编译本机程序与远端替身

同一份 Go 源码同时产出本机 `ccr` 与远端替身 `ccr-darwin-arm64`（两者放在同目录，`ccr init` 会自动发现并上传部署）：

```powershell
# Windows (PowerShell)
git clone https://github.com/evepupil/CCRemote.git
cd CCRemote
.\build.ps1
# 如需同时编译 darwin-amd64 与 linux-amd64 远端替身：
.\build.ps1 -All
```

```sh
# macOS / Linux / Git Bash
git clone https://github.com/evepupil/CCRemote.git
cd CCRemote
./build.sh
# 加 --all 额外构建 darwin-amd64 与 linux-amd64
./build.sh --all
```

将产出目录加入系统 `PATH`，执行 `ccr version` 验证可用。

### 3. 初始化、挂载项目并开工

```sh
# 1. 初始化连接、建用户隔离工作区并部署远端 git 替身
ccr init --user alice --host alice@192.168.0.68 --install-key

# 2. （可选）全链路体检，确认 Mutagen / SSH / 远端 claude / git 替身均为 OK
ccr doctor

# 3. 挂载本地项目目录（自动建立代码 + 记忆两路双向同步）
ccr add /path/to/my-project

# 4. 直接启动远端 Claude Code（在项目目录内自动识别当前项目，否则出菜单选择）
ccr
```

---

## 供应商模式

远端 Claude Code 的后端可在三种模式间随时切换（`ccr provider`），仅向远端会话注入环境变量，不修改远端代码：

| 模式 | 切换命令 | 远端需要登录 Claude 吗 | 请求出口 | 说明 |
| --- | --- | --- | --- | --- |
| `login`（默认） | `ccr provider login` | 需要（远端自行登录） | 远端机器 | 标准用法，远端使用自身网络与订阅账号 |
| `local` | `ccr provider local --from-claude-settings`<br>`ccr provider local --url http://127.0.0.1:3425 --token xxx` | 不需要 | 本机 | 额外开启第二条 `ssh -R` 隧道指向本机 Anthropic 兼容端点，支持一键抄写本机 `~/.claude/settings.json` 的 `env` |
| `direct` | `ccr provider direct --url https://... --key xxx` | 不需要 | 远端直连目标端点 | 远端可直接访问该 API 端点时使用，不开供应商隧道 |

切换后可随时运行 `ccr provider test`，临时建隧道从远端请求 `/v1/models` 校验连通性与返回码。Git 隧道与供应商隧道使用各自独立端口并行运行，互不干扰。

---

## 同步与隔离边界

| 内容 | 处理策略 | 原因与细节 |
| --- | --- | --- |
| 项目代码与项目内 `.claude/` | **Mutagen 实时双向同步** | `--mode=two-way-safe`，两端同时改同一文件记为冲突，保留双方内容 |
| 项目记忆 `memory/` | **Mutagen 实时双向同步** | 按两端路径编码映射 `~/.claude/projects/<本地编码>/memory` ⇄ `<claude_dir>/projects/<远端编码>/memory` |
| `.git` 目录 | **有意不同步（走反向隧道）** | 防止双端写坏仓库对象；远端 `git` 经 `bin/git` 替身回本机执行 |
| `.credentials.json` / SSH 密钥 / `~/.claude.json` | **严格不同步** | 账号凭证、私钥和本机全局配置留在各自机器 |
| `node_modules`、`dist`、`.next`、`target/` 等 26 类路径 | **默认忽略** | 各平台依赖与产物独立安装构建，项目根可放 `.ccrignore` 追加规则 |
| 历史会话 `*.jsonl` | **一次性按需搬家** | 追加写文件不实时同步，使用 `ccr sessions import / export` 迁移并自动改写 `cwd` |

---

## CLI 命令参考

```sh
# 初始化与环境体检
ccr init --user <名字> --host <user@host|ssh别名> [--port 22] [--identity 私钥] [--root ~/ccr/名] [--mutagen 路径] [--mac-binary 路径] [--install-key]
ccr doctor

# 项目管理
ccr add [目录] [--name 名字]
ccr ls
ccr rm <项目名> [--purge-remote]

# 启动远端 Claude Code 会话
ccr                                  # 当前目录匹配或编号选项目
ccr <项目名>                          # 直进指定项目
ccr open <项目名> [--safe] [--no-tmux]

# 同步状态、冲突处理与暂停恢复
ccr status
ccr sync [项目名]
ccr sync --conflicts <项目名>
ccr sync <项目名> --resolve <相对路径> --keep local|remote
ccr sync --pause | --resume

# 供应商模式切换与连通测试
ccr provider [show|login|local|direct|test]
ccr provider local --from-claude-settings
ccr provider local --url http://127.0.0.1:3425 --token <token> [--env K=V]
ccr provider direct --url https://api.example.com --key <key> [--env K=V]

# 历史会话一次性搬家（自动改写 cwd 字段）
ccr sessions import <项目名> [--dry-run] [--force] [--since 7d] [--no-rewrite]
ccr sessions export <项目名> [--dry-run] [--force] [--since 7d] [--no-rewrite]

# 保活与同环境排查
ccr tunnel                           # 前台每 15 秒探测并断线重连
ccr exec <项目名> -- <远端命令>       # 带相同环境变量与双隧道执行单条命令
ccr version
```

---

## 仓库结构与开发测试

```text
CCRemote/
├── cmd/ccr/                 # CLI 入口（同时作为远端 bin/git 替身入口）
├── internal/app/
│   ├── commands.go          # 子命令编排、init/open/status/doctor/tunnel/exec
│   ├── config.go            # 本地配置、SSH 别名展开与受管 ~/.ssh/config 维护
│   ├── projects.go          # 项目注册表与路径映射
│   ├── mutagen.go           # Mutagen 双路同步、内置忽略列表与冲突解析
│   ├── gitproxy.go          # 本机一次性 GitProxy 与远端 GitShim 替身
│   ├── provider.go          # login / local / direct 三模式与连通测试
│   ├── sessions.go          # 历史对话 .jsonl 双向搬运与 cwd 改写
│   └── ssh.go               # 主机指纹核对、短连接执行与保活重连
├── web/                     # 官方宣传站点源码（ccremote.chaosyn.com）
├── docs/                    # 方案文档与 README 矢量素材（docs/assets/）
├── build.ps1 / build.sh     # 跨平台一键构建脚本
└── LICENSE                  # MIT 开源协议
```

### 运行检查与测试

```sh
go vet ./...
go test ./...
```

---

## 延伸阅读

- [首版方案与技术决策](docs/首版方案.md)
- [宣传站点源码说明](web/README.md)

## 参与贡献

欢迎通过 Issue 或 Pull Request 参与改进：

1. Fork 本仓库并创建分支（`git checkout -b feat/your-feature`）。
2. 提交前确认 `go vet ./...` 与 `go test ./...` 全部通过。
3. 发起 Pull Request 并附带清晰的改动说明。

## 开源协议

本项目基于 [MIT License](LICENSE) 开源。
