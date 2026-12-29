# 双平台验证

按本次改动选择相关检查；命令成功只证明对应阶段，不能代替安装、界面或更新验证。CI 入口以 `.github/workflows/ci.yml` 为准，发布入口以 `.github/workflows/release.yml` 为准。

运行验收部分是待完整复跑的配方，不代表当前版本已通过双平台实测。

## 跨平台版（Go）

Go 版 CI 在 Linux 上运行 [AGENTS.md](../AGENTS.md) 中的 `go vet` 和 `go test`，构建 Linux 版，并交叉编译 macOS arm64 和 Windows amd64 版。测试在内存里操作窗口，不碰系统剪贴板。

Linux 实机检查用独立的 `HOME` 和无头 KWin，不影响当前桌面：

```bash
HOME=<临时目录> XDG_RUNTIME_DIR=<临时目录，权限 700> dbus-run-session -- \
  kwin_wayland --virtual --width 1600 --height 1000 --socket wl-mcga --exit-with-session <脚本>
```

脚本里设 `WAYLAND_DISPLAY=wl-mcga`，用 `wl-copy` 复制，检查浮层的位置、高度和倒计时、历史窗口、再次启动时打开已有实例、收到 SIGTERM 后退出。必须换掉 `HOME`：会话会拉起输入法等服务，它们退出时会改写配置。托盘、全局快捷键和开机自启要在真实桌面上检查。

KDE Wayland 在隔离桌面中核对以下行为。

- 新配置默认启用 Meta+Shift+V，已有配置保留关闭状态和自定义组合。以 KDE 实际分配的按键打开历史。检查深浅面板上都能看清蓝白剪贴板图标。
- 在文本编辑器中打开历史。未授权、拒绝或撤销键盘权限后，回车仅复制并关闭。授权本身不发送按键。授权后回车粘贴所选原文或结果，Ctrl+1 到 Ctrl+9 粘贴相应原文。剪贴板被替换后不发送按键。KDE 把按键发给恢复焦点的窗口，不能锁定目标进程。
- 允许记住键盘授权，重启应用和隔离会话的 Portal，确认恢复后快捷键可用、旧按键不重放，授权文件仅本人能读写。停用后文件消失，重启不申请键盘权限。仅授权本次运行时不保存令牌。
- 分别复制 HEIC 图片和文件，打开预览，检查原图、滚轮缩放、拖动、双击复位和 Esc 关闭。文件已移走时保留缩略图。损坏的 HEIC 不应生成伪图片。
- 在浮层和历史中预览带音轨的 MP4，检查暂停、继续、进度、静音和关闭。切换记录或关闭窗口应停止播放，预览不创建下载任务。
- 登录 gh 后复制 GitHub 仓库、PR 和 Issue 链接，检查简介、标题和去重。单独复制同一 PR 的 files、commits 和带锚点页面，历史保留最后的完整链接和置顶状态。包含链接的不同句子各自保留。关闭 GitHub 解析器后不应查询。

macOS 与 Windows 还需实机检查：托盘、剪贴板监听、粘贴回原应用（macOS 需要辅助功能授权）、全局快捷键、多显示器和缩放下的浮层位置。

## 旧版构建与已有检查

macOS 在 `macos/` 下执行：

```bash
source ~/.zshrc
swift build
swift run MCGASmokeTests
```

macOS smoke 使用测试用 HTTP fetch 和临时自定义解析器配置，不读取本机的自定义解析器配置。

Windows 在仓库根目录执行：

```powershell
dotnet build windows/MCGA.csproj
dotnet run --project windows-smoke-tests/MCGASmokeTests.csproj
```

Windows 回归程序需要 Windows 桌面会话，会替换并清空该会话的剪切板，只在隔离测试会话中运行。它覆盖格式查询、数据读取失败后继续监听下一次变化，不代表完整 UI 回归；在 macOS 上交叉构建不能代替运行此程序。

## 安装与运行

macOS 安装沿用 [AGENTS.md](../AGENTS.md) 的构建、替换 `/Applications/MCGA.app`、签名检查和重启流程。签名身份保持不变时保留辅助功能授权，不例行重置权限。

Windows 发布构建沿用 release workflow 的 `win-x64`、self-contained、单文件参数。替换用户正在使用的程序前核对目标路径和授权；安装后确认运行进程路径、设置页版本与目标产物一致。本地和目标文件可分别用 `shasum -a 256` 与 PowerShell `Get-FileHash -Algorithm SHA256` 核对，不能只看文件名。

通过真实桌面入口检查本次涉及的行为：

- 同一组输入在两端产生一致的解析结果；自定义 command 的完整输出和复制内容符合 README。
- 历史去重、置顶、筛选、删除及输入法组字期间的快捷键行为一致。
- 浮层排列、关闭、晚到结果和从浮层连续解析符合 README；从历史复制不重新触发解析。
- 粘贴回原应用、全局快捷键和视频下载分别验证。远程桌面无法可靠注入按键、缺少 `yt-dlp` 或 `ffmpeg` 时，说明未覆盖的具体行为。

使用不含个人信息的测试内容，不清空用户历史；结束后只清理本次测试记录、文件和进程，保留原有配置。

## 自动更新与发布

发布、更新已安装程序分别需要对应授权。构建或 CI 通过不代表新版本已发布，发布成功也不代表用户机器已更新。

Windows 更新检查：

- Release 同时提供 `MCGA.exe` 与 `MCGA.exe.sha256`，下载文件的 SHA-256 与校验文件一致。
- 从设置页或通知区域菜单检查更新并安装；重启后核对版本和运行路径，并确认旧文件 `MCGA.exe.old` 已清理。
- 修改更新逻辑时，在隔离安装目录验证缺少校验文件、校验不匹配和安装目录不可写的失败路径，原安装文件不能被错误替换。

macOS 更新沿用 Sparkle，核对 release workflow 生成的 `MCGA.zip`、签名及 `appcast.xml`。下载渠道与 Windows 不同，不将一端更新成功当作双平台更新成功。

记录源码提交、产物校验值、安装版本、实际操作和结果；本轮未执行的步骤标为未验证，不沿用历史会话的通过结论。
