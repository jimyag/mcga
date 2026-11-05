# 双平台验证

按本次改动选择相关检查；命令成功只证明对应阶段，不能代替安装、界面或更新验证。CI 入口以 `.github/workflows/ci.yml` 为准，发布入口以 `.github/workflows/release.yml` 为准。

运行验收部分是待完整复跑的配方，不代表当前版本已通过双平台实测。

## 构建与已有检查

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
