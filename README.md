# KiiChat

<img src="docs/icon.png" width="96" align="right" alt="KiiChat 图标" />

一个安静、阅读优先的桌面大模型聊天客户端，使用 **Go** 与 **[MyGo](https://mygo.run)** 的原生 UI 编写。默认连接本机的 **Magpie** 网关，也可以添加任意 OpenAI 兼容接口。

![纸面主题](docs/screenshot-light.png)

<details>
<summary>墨色主题（暮色）</summary>

![暮色主题](docs/screenshot-dark.png)

</details>

<details>
<summary>等待回复</summary>

![等待回复](docs/screenshot-waiting.png)

</details>

<details>
<summary>悬停会话：展开关闭按钮</summary>

![悬停会话](docs/screenshot-hover.png)

</details>

<details>
<summary>主题设置</summary>

![主题设置](docs/screenshot-themes.png)

</details>

## 设计

- **历史侧栏 + 单栏阅读。** 左侧是一条 248px 的历史侧栏，按「今天 / 昨天 / 过去 7 天 / 过去 30 天 / 更早」分组，每组可折叠成风琴条；中间是顶部最近会话胶囊、不超过 720px 的阅读区和悬浮输入坞。侧栏可收起，设置以整页浮层出现。标题栏左侧显示应用图标与 KiiChat 字标。
- **纸面与墨色。** 六套内置主题（纸面、晨雾、草甸、暮色、潮汐、杏色），每套都有浅色/深色外观。浅色主题是暖纸与墨，深色主题是墨底与浅墨；选择会记住。[Kero](https://github.com/egoist/kero) 的 paper 系列是灵感来源。
- **安静的操作。** 复制/分支/重试等动作在悬停或键盘聚焦时淡入；会话胶囊悬停时展开，思考过程平滑展开/收起，弹层淡入上浮；所有动效都短、轻、ease-out。
- **键盘优先。** `⌘K` / `Ctrl+K` 打开命令面板；`⌘N` / `Ctrl+N` 新建对话；Enter 发送，Shift+Enter 换行。

## 功能

- **默认 Magpie。** 首次启动预置本机 Magpie 网关（`http://127.0.0.1:3425/v1`，API Key `magpie`，默认模型 `group/deepseek-flash`）。Magpie 需要在本机运行；也可以随时换成其他供应商。
- **供应商与模型。** 支持 OpenAI Chat Completions、OpenAI Responses、Anthropic Messages 三种接口格式。新增供应商时可以点「自动检测」，通过模型列表和一次最小请求判断协议；点「获取模型」拉取目录后，每个模型会显示上下文、输出能力、推理等级、模态、工具支持与价格，用 +/− 或全选/清空挑选。
- **模型与思考强度。** 输入框左下角有两个独立选择器：模型，以及思考强度（默认 / 低 / 中 / 高）。选择会绑定到当前会话，每个会话单独记忆。没有额外的「输出上限」设置，Chat Completions / Responses 交给模型决定，Anthropic 使用模型目录里的输出能力。
- **流式对话。** 发送后立即显示带转圈的「正在等待回复…」气泡，首个 token 或思考内容到达后自动换成正文；新消息和流式回复会把阅读位置保持在底部，打开长会话也直接落在最新一条。SSE 逐字输出，Markdown 渲染、代码高亮；支持 DeepSeek/GLM 的 `reasoning_content`、Responses 的 reasoning summary 与 Anthropic 的 thinking，思考过程可折叠。
- **消息操作。** 复制、以某条消息为起点新建会话（分支）、重新生成；用户消息可以编辑并重发。失败原因显示在消息下方，重试按钮变红；生成中可以随时停止，已生成的部分会保留并标注「已停止生成」。
- **会话管理。** 顶部胶囊用于最近会话的快速切换，未选中项有浅色边框；未悬停时宽度只贴合标题，悬停后展开并露出叉号；标题过长时才压缩其他会话为省略形式。左侧历史侧栏按最后活动时间分组，每组是可折叠的风琴条，行内悬停同样出现关闭叉号。点击叉号关闭会话（带「撤销」），右键可重命名或永久删除（需要二次确认）。标题自动取第一条消息。
- **对话参数。** 设置里可写全局系统提示词、设置采样温度（0–2，留空用接口默认值）；三种接口格式会分别用正确的方式携带它们。
- **代理设置。** 跟随系统、不使用代理、自定义代理三选一。Windows 下「跟随系统」会读取 Internet Settings，其他平台读取代理环境变量。
- **本地状态。** 全部状态存于一个 JSON 文件，没有服务端、账号或遥测；API Key 以本机密钥混淆存储（不是系统钥匙串级加密）。
- **单个二进制。** 纯 Go、无 cgo；MyGo 原生 UI 不依赖 webview。

## 快速开始

需要 **Go 1.27.3+**。默认供应商是 Magpie，所以先在本机启动 Magpie（默认监听 `127.0.0.1:3425`）。

```sh
git clone https://github.com/luzov/KiiChat.git
cd KiiChat
go run .
```

开发时热重启：

```sh
go tool mygo dev
```

配置文件（删除即可重置全部状态）：

| 系统 | 路径 |
| --- | --- |
| Windows | `%APPDATA%\KiiChat\config.json` |
| Linux | `~/.config/KiiChat/config.json` |
| macOS | `~/Library/Application Support/KiiChat/config.json` |

从旧版 KiiChat 升级时，配置会被读取：已有供应商保留，Magpie 作为默认供应商补齐一次；已经绑定了其他供应商的旧会话保持原绑定。

## 使用

1. 启动 Magpie，再启动 KiiChat。输入框左下角应显示 `group/deepseek-flash`。
2. 直接输入并按 Enter。点左下角的模型名切换模型；旁边的思考图标切换思考强度。
3. 顶部胶囊切换或新建会话；`＋ 新对话` 也可以。悬停会话胶囊会出现叉号，点击关闭并可在提示里撤销。`⌘K` / `Ctrl+K` 搜索会话、新建对话、打开设置或切换明暗。
4. 右上角齿轮打开设置：
   - **外观**：六套主题 × 浅色/深色。
   - **对话**：全局系统提示词与采样温度。
   - **网络**：代理方式。
   - **模型**：供应商列表、接口格式（可自动检测）、Base URL、API Key、获取模型。
5. 在「模型」里点「自动检测」确认接口格式，再点「获取模型」。Magpie 会返回当前所有模型和参数；用 +/−（或全选/清空）挑选，完成后写入供应商。

## 兼容性

| 格式 | 对话接口 | 模型列表 | 鉴权 |
| --- | --- | --- | --- |
| OpenAI Chat Completions | `POST /chat/completions` | `GET /models` | `Authorization: Bearer` |
| OpenAI Responses | `POST /responses` | `GET /models` | `Authorization: Bearer` |
| Anthropic Messages | `POST /messages` | `GET /models` | `x-api-key` + `anthropic-version` |

- Magpie 默认使用 Chat Completions 形状，一个地址聚合多个供应商与模型。
- 输出上限：不再作为供应商设置发送。Chat Completions 和 Responses 不固定 `max_tokens` / `max_output_tokens`；Messages 接口必填，因此使用模型目录里的输出能力，目录没有时回退 8192，并确保大于思考预算。
- 思考强度（协议层常称 reasoning effort）：Chat Completions 发 `reasoning_effort`，Responses 发 `reasoning.effort`，Anthropic 换算成 `thinking.budget_tokens`（低/中/高 = 1024/4096/8192）。不支持的接口可能忽略或拒绝该字段。

## 主题

六套主题都来自同一套纸面/墨色 token，每套有浅色与深色：

| 主题 | 气质 |
| --- | --- |
| 纸面 | 暖米白与深墨蓝，最接近纸张 |
| 晨雾 | 冷蓝灰，像清晨的窗 |
| 草甸 | 柔和绿灰，安静 |
| 暮色 | 藕紫与墨，偏夜间阅读 |
| 潮汐 | 青灰与海玻璃 |
| 杏色 | 暖橙与深褐 |

所有颜色走 `s.Palette` token，切换主题时只换 `ui.Theme`，不重建界面。

## 数据与隐私

所有状态都在一个 JSON 文件里：供应商、会话与消息（含思考过程）、主题与明暗、代理、界面偏好。

- API Key 以 `enc:v1:` 前缀存储，使用同目录 `install.key` 做 XOR + base64 混淆。它不是系统钥匙串/DPAPI 级加密；不要把 `config.json` 和 `install.key` 一起发给别人。
- 除了你主动发起的接口请求（`{base_url}/models`、`{base_url}/chat/completions` 等），程序不访问其他网络地址，没有遥测。
- 删除 `config.json` 即可重置；`config.json.invalid` 是无法解析时自动备份的旧文件。

## 构建与分发

```sh
go build                        # 当前平台的二进制
go test ./...                   # 单元测试与无窗口 UI 测试
go vet ./...
go tool mygo build              # MyGo 打包：build/<os>-<arch>/
```

`go tool mygo build` 会生成对应平台的 app bundle / 安装包 / 可执行文件，并使用 `resources/icon.png`。应用图标是纸面底的墨色聊天气泡，1024×1024。

当前仓库的 `release.yml` 只构建三个平台的**便携单文件**并挂到 Release；需要安装包、签名或公证时，用 `go tool mygo build` 在各平台自行打包。

## 已知限制

- 只有对话：没有工具调用、图片、文件附件、语音。
- 单窗口；所有会话在一个 JSON 文件里，不分页。
- 系统提示词与采样温度是全局设置，不能按会话覆盖。
- 分支会复制消息，不共享后续对话。
- 思考强度是尽力而为：不同网关支持的等级不同，Magpie 的模型当前支持 low/high/max，界面统一显示低/中/高，由网关决定如何映射。
- API Key 是本机混淆，不是系统级加密。
- Windows 是主要验证平台；macOS / Linux 编译通过，但 UI 细节未逐项手工验证。

## 开发

架构、约定与验证方法见 [AGENTS.md](AGENTS.md)，视觉规范见 [DESIGN.md](DESIGN.md)。

```sh
go test ./...                   # store / api / 无窗口 app 测试
go vet ./...
go build
go tool mygo dev
```

`scripts/` 下是在没有键盘、看不到画面时验证界面的 Windows 辅助脚本：

- `buttons.ps1 -Process kiichat-dev -All`：导出无障碍树（名称、b64、位置）。
- `invoke.ps1 -Process kiichat-dev -NameB64 <b64>`：通过 UI Automation 调用按钮。
- `setvalue.ps1 -Process kiichat-dev -Name 消息 -Value "..."`：向输入框写入文本。
- `click.ps1` / `clickcap.ps1`：DPI 感知的合成点击。
- `capture.ps1`：按窗口像素截图。

端到端验证直接使用本机 Magpie，不再提供 mock 服务。

## 技术栈

| 部分 | 选型 |
| --- | --- |
| 语言 | Go 1.27 |
| UI | MyGo `v1.0.0-beta.11` 原生 UI（GPU 绘制，无 webview） |
| Markdown | `github.com/egoist/mygo/ui/markdown`，为流式回复设计 |
| 网络 | 标准库 `net/http`，SSE 解析三种接口形状 |
| 存储 | `encoding/json`，原子写入单个配置文件 |
| 图标 | Lucide（ISC），嵌入二进制 |

## 许可

[MIT](LICENSE)
