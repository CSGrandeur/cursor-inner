<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/banner-dark.svg">
    <img src="docs/images/banner-light.svg" alt="cursor-inner" width="100%">
  </picture>
</p>

<p align="center">
  给 Codex、反重力、Cursor、Grok、Gemini 单独挂代理（免开系统 TUN）· Cursor 与反重力切号 · Cursor 接入自定义模型
</p>

<p align="center">
  <a href="https://github.com/CSGrandeur/cursor-inner/releases/latest"><img src="https://img.shields.io/github/v/release/CSGrandeur/cursor-inner?style=flat-square&color=ff5a2b&label=release" alt="Release"></a>
  <a href="https://github.com/CSGrandeur/cursor-inner/releases"><img src="https://img.shields.io/github/downloads/CSGrandeur/cursor-inner/total?style=flat-square&color=151514&label=downloads" alt="Downloads"></a>
  <a href="https://github.com/CSGrandeur/cursor-inner/stargazers"><img src="https://img.shields.io/github/stars/CSGrandeur/cursor-inner?style=flat-square&color=151514&label=stars" alt="Stars"></a>
  <a href="#安装"><img src="https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-151514?style=flat-square" alt="Platform"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.26-151514?style=flat-square&logo=go&logoColor=white" alt="Go"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/CSGrandeur/cursor-inner?style=flat-square&color=151514" alt="License"></a>
</p>

<p align="center">
  <b>简体中文</b> · <a href="README.en.md">English</a>
  <br>
  <a href="#主要功能">主要功能</a> · <a href="#界面">界面</a> · <a href="#安装">安装</a> · <a href="#使用">使用</a> · <a href="#流量路径">流量路径</a> · <a href="#常见问题">常见问题</a>
</p>

---

一个跑在本机的轻量工具，用来处理用 AI 客户端时最常碰到的三件事：不想开全局 TUN 又要让指定软件走代理、多账号来回切、以及在 Cursor 里用自己的模型接口。支持 Windows、macOS、Linux，配置页可切换中英文，只监听 `127.0.0.1`。

> 模型接口按服务商规则计费。cursor-inner 是独立开源项目，与 Cursor、Anthropic、Google、OpenAI、xAI 无关。

## 主要功能

### 1. 按进程挂代理（免开系统 TUN）

填一个出站代理（`socks5` 或 `http`，带认证也行），就能单独接管 **Codex**、**反重力（Antigravity）**、**Cursor**、**Grok** 和 **Gemini**，不动系统代理和 `hosts`。

- **默认只代理官方域名**：OpenAI、Google / Antigravity / Gemini、Cursor、x.ai 等官方地址走代理，局域网和日常网页直连；随时可以切到“全局”，或按需打开仅官方 TUN / 严格模式。
- **支持 WSL**：接管反重力时，WSL 里的语言服务和远程下载一起走代理，不用改系统或 WSL 配置。

### 2. Cursor 与反重力多账号切换

在**账号**页集中管理 **Cursor** 和 **反重力** 账号，两个标签按最近使用的软件自动排在前面。

- **多种录入方式**：浏览器授权登录、粘贴 Token / Cookie、JSON 批量导入，或者直接导入当前软件已登录的账号；支持导出本机备份。
- **配额与切换**：查看 `ULTRA`、`PRO+`、`PRO`、`PLUS`、`FREE` 档位、剩余配额和重置时间；点切换会自动关闭软件、写入凭据并按当前接管设置重新打开。

### 3. 在 Cursor 里用自定义模型

接入 OpenAI Chat、OpenAI Responses、Anthropic 兼容接口，只追加在 Cursor 模型列表末尾，官方模型原样转发、互不干扰。

- **按供应商分组**：同一服务商共用地址、接口类型和密钥，支持在组头切换多个套餐（如按量付费 / Token Plan），单个模型也可以单独覆盖设置。
- **兼容 Agent 工具**：支持上游模型拉取和能力测速；模型支持工具调用时，可以在 Agent 里读改文件、跑命令、调 MCP 和子代理，支持中断恢复与备用模型兜底。

## 界面

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/window-accounts-zh-dark.png">
    <img src="docs/images/window-accounts-zh-light.png" alt="账号管理与切换页面" width="90%">
  </picture>
  <br>
  <sub>账号页：查看档位与余量，一键切换 Cursor / 反重力账号</sub>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/window-zh-dark.png">
    <img src="docs/images/window-zh-light.png" alt="自定义模型与分组探测页面" width="90%">
  </picture>
  <br>
  <sub>模型页：分组管理、套餐切换、能力测试与模型探测</sub>
</p>

## 安装

**macOS / Linux**

```bash
curl -fsSL https://raw.githubusercontent.com/CSGrandeur/cursor-inner/main/install.sh | sh
```

**Windows（PowerShell）**

```powershell
irm https://raw.githubusercontent.com/CSGrandeur/cursor-inner/main/install.ps1 | iex
```

脚本会按系统和架构下载对应版本，校验 `SHA256SUMS.txt` 后装到当前用户目录，不需要管理员权限。安装指定版本可设 `CURSOR_INNER_VERSION=v0.7.5`。

<details>
<summary>安装位置</summary>

| 平台 | 路径 | 启动方式 |
| --- | --- | --- |
| Windows | `%LOCALAPPDATA%\Programs\cursor-inner\` | 开始菜单里的 `cursor-inner` |
| macOS | `~/.local/bin/cursor-inner` | 终端运行 `cursor-inner` |
| Linux | `~/.local/bin/cursor-inner` | 应用菜单或终端运行 `cursor-inner` |

</details>

<details>
<summary>首次接管 Cursor：信任本机证书</summary>

首次接管 Cursor 时，程序会在本机生成根证书 `cursor-inner Local CA` 并请求系统信任。不信任的话，Cursor 无法通过本机代理连网。

| 平台 | 提示内容 |
| --- | --- |
| Windows | 系统弹窗询问是否安装证书，选“是” |
| macOS | 要求输入登录密码，把证书加入登录钥匙串并设为信任 |
| Linux | 弹出 polkit 授权框（缺少 `certutil` 时会一并安装） |

无桌面环境时，配置页和终端会给出可直接复制的 `sudo` 命令。

</details>

<details>
<summary>手动下载</summary>

从 [Releases](https://github.com/CSGrandeur/cursor-inner/releases/latest) 下载：

| 平台 | 文件 |
| --- | --- |
| Windows 10 / 11 | `cursor-inner-<版本>-windows-amd64.exe` |
| macOS（Apple 芯片 / Intel） | `cursor-inner-<版本>-darwin-arm64.tar.gz` / `darwin-amd64.tar.gz` |
| Linux（x86_64 / ARM64） | `cursor-inner-<版本>-linux-amd64.tar.gz` / `linux-arm64.tar.gz` |

二进制未做代码签名。通过安装脚本安装通常不会被拦截；如果是浏览器手动下载的：
- **Windows**：先在 PowerShell 执行 `Unblock-File .\cursor-inner-<版本>-windows-amd64.exe`
- **macOS**：先执行 `xattr -d com.apple.quarantine cursor-inner`

</details>

## 使用

1. 启动 `cursor-inner`，浏览器会自动打开本机配置页。顶栏可直接点“启动 Cursor / Codex / Grok / 反重力 / Gemini”，按当前接管设置拉起对应程序。
2. **只做应用代理**：在**网络**页填出站代理地址，打开想接管的软件开关即可（默认仅官方流量走代理）。
3. **切换账号**：在**账号**页的 **Cursor** 或**反重力**标签里添加、导入并切换。
4. **在 Cursor 里加自定义模型**：在**模型**页填接口或新建分组（记不住模型名可以点“探测模型”），点“测试”确认可用后回到 Cursor 选中。Cursor 已打开时约每 5 分钟聚焦刷新一次列表；想立刻生效，到 Cursor Settings → Models 点 `Refresh model list` 或执行 `Reload Window`。
5. **退出**：在页面点“退出”（Windows 点右上角关闭默认收到托盘，右键托盘图标退出）。退出时会自动还原 Cursor 原有代理设置，并询问是否一并关闭已接管的软件；下次打开可在顶栏选择“恢复”或“忽略”。

> [!IMPORTANT]
> Cursor 里选 **Auto** 只会调度官方模型。要用自己的模型，需要在模型列表里手动点选。

### 配置页各标签说明

地址栏加上 `#models`、`#accounts`、`#network`、`#general`、`#update` 可直达对应页面。

| 标签 | 主要内容 |
| --- | --- |
| **模型** | 仅用于 Cursor。管理自定义模型与分组、多套餐切换、能力测试、复制配置；支持按模型覆盖上下文/最大输出、图片限额、推理开关、Fast、缓存键和备用模型（鉴权失败或限流时自动兜底）。 |
| **账号** | 管理 Cursor（JWT / Cookie / `user_xxx::eyJ...` / JSON）和反重力（`1//` refresh token / JSON）账号。支持浏览器登录、导入当前账号、逐号刷新配额、本地备份导出；切号时自动同步本机与 WSL 凭据，任一侧失败会回滚。 |
| **网络** | 代理地址（留空直连，只填 `主机:端口` 自动识别 socks5/http）、代理范围（全局 / 仅官方）、五个软件的接管开关、TUN 模式和严格模式。如果比代理软件先启动，状态栏会显示“等待代理…”，代理就绪后自动接上，期间官方流量不会偷跑直连。 |
| **通用** | 配置 OpenAI 兼容出图接口（供 Agent 调 `GenerateImage`）、开机启动；Windows 下额外提供“后台运行”和“通知”开关。 |
| **更新** | 检查并安装带签名校验的新版本，热更新时正在运行的 Cursor 和 Grok 无需重启，校验失败会自动回退。 |

<details>
<summary>命令行参数</summary>

| 参数 | 说明 |
| --- | --- |
| `--no-takeover` | 只开配置页，不改 Cursor 设置，也不关闭已有 Cursor |
| `--debug` | 使用临时数据目录另起一个实例，不影响当前正在用的 Cursor 和 Grok |
| `--verbose` | 在终端打印调试日志 |
| `--data-dir <目录>` | 指定数据目录 |

</details>

## 流量路径

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/flow-zh-dark.svg">
    <img src="docs/images/flow-zh-light.svg" alt="cursor-inner 流量分流示意图" width="100%">
  </picture>
</p>

- **Cursor**：配置了代理的流量先到本地 `127.0.0.1`。自定义模型由本机直接发往你配置的接口；官方模型原样转发；其他主机按隧道直透、不解密。
- **Codex / 反重力（含 WSL）/ Grok / Gemini**：通过进程级代理参数或本机回环桥转发到你的出站代理，不开全局 TUN；“仅官方”模式下非官方主机直接直连。
- **Gemini 桌面端说明**：新版 Gemini 桌面端在命令行拒绝 `--proxy-server`，接管会改用进程代理环境并禁用 QUIC，窗口内网页走系统代理或仅官方 TUN。

## 已知限制

- 网页搜索聚合 Bing、DuckDuckGo 和百度；百度触发验证页时会保留另外两家结果。
- 选中自定义模型时，输入框里打 `@` 不会弹出文件菜单，可直接把文件拖进对话或用 `Add to Chat`。
- 上游接口不返回缓存统计时，界面不会显示缓存命中数。
- 反重力账号的登录与刷新需要本机先安装反重力客户端。
- HTTP 代理无法拦截 3478 端口的 STUN/TURN；若使用反重力 Remote Control 等依赖 WebRTC 的功能，需按需开启仅官方 TUN。

## 常见问题

<details>
<summary>选了 Auto，为什么没走到自定义模型？</summary>

Auto 只在官方模型之间选择。要在对话里用自定义模型，请在模型列表中手动选中它。

</details>

<details>
<summary>同一个对话里，自定义模型和官方模型可以来回切吗？</summary>

可以。自定义模型调用过工具后切回官方模型，或从官方模型切到自定义模型，都可以接着同一段上下文继续。

</details>

<details>
<summary>自定义模型能改文件、跑命令吗？</summary>

只要模型支持工具调用就可以。在 Agent 里能读改删文件、改 Notebook、跑命令、调 MCP 和拉起子代理；修改文件会先展示 diff，接受后才写入。提交说明、对话标题和 Tab 补全仍走 Cursor 官方。

工具执行期间靠心跳维持会话；如果连接中断，本轮会暂停并保留已发出的工具状态等待恢复，不会自动重复执行有副作用的操作。

</details>

<details>
<summary>API 密钥和账号凭据存在哪？</summary>

| 平台 | 数据目录 |
| --- | --- |
| Windows | `%APPDATA%\cursor-inner\` |
| macOS | `~/Library/Application Support/cursor-inner/` |
| Linux | `~/.config/cursor-inner/`（或 `$XDG_CONFIG_HOME/cursor-inner/`） |

`config.json` 存代理、开关和模型配置（**API 密钥明文保存**）；`cursor-accounts.json` 和 `antigravity-accounts.json` 存账号凭据。文件权限均为仅当前用户可读，配置页和本机代理只听 `127.0.0.1`。

</details>

<details>
<summary>cursor-inner 意外退出了，Cursor 会断网吗？</summary>

不会。主进程退出或被结束时会自动还原原来的代理设置并关闭接管中的 Cursor，重新打开即可恢复。

</details>

<details>
<summary>Cursor 升级后还能用吗？</summary>

官方模型不受影响；自定义模型由本机处理。如果 Cursor 改动协议导致异常，升级到最新版 `cursor-inner` 并重启一次 Cursor 即可。

</details>

<details>
<summary>如何彻底卸载？</summary>

1. 如果开过开机启动，先在配置页关掉，再点“退出”。
2. 删除本机根证书：

   | 平台 | 命令 |
   | --- | --- |
   | Windows | `certutil -user -delstore Root "cursor-inner Local CA"` |
   | macOS | `security delete-certificate -c "cursor-inner Local CA" ~/Library/Keychains/login.keychain-db` |
   | Linux（NSS） | `certutil -d sql:$HOME/.pki/nssdb -D -n "cursor-inner Local CA"` |
   | Debian / Ubuntu | `sudo rm /usr/local/share/ca-certificates/cursor-inner.crt && sudo update-ca-certificates --fresh` |
   | Fedora / RHEL | `sudo rm /etc/pki/ca-trust/source/anchors/cursor-inner.pem && sudo update-ca-trust` |
   | Arch 等 | `sudo trust anchor --remove ~/.config/cursor-inner/ca/ca.crt` |

3. 删除数据目录和程序文件。用安装脚本装的，顺手删掉开始菜单的 `cursor-inner.lnk`（Windows）或 `~/.local/share/applications/cursor-inner.desktop`（Linux）。

</details>

## 从源码构建

需要 Go 1.26+：

```bash
go test ./...
./build.sh windows
./build.sh darwin arm64
VERSION=v0.7.5 ./build.sh linux
```

## 致谢

Cursor 协议处理参考了 [cursor-byok](https://github.com/leookun/cursor-byok)。第三方依赖许可证见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

---

<p align="center">
  <img src="assets/icon.svg" width="28" alt=""><br>
  <sub><a href="LICENSE">MIT</a> © 2026 CSGrandeur · <a href="CHANGELOG.md">更新日志</a> · <a href="SECURITY.md">安全策略</a></sub>
</p>
