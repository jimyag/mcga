using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Text.Json;

namespace MCGA
{
    public enum AppLanguage
    {
        Zh,
        En
    }

    public enum AppTheme
    {
        System,
        Light,
        Dark
    }

    public static class AppThemeResolver
    {
        public static bool IsDark(AppTheme theme)
        {
            if (theme == AppTheme.Dark) return true;
            if (theme == AppTheme.Light) return false;
            object? value = Microsoft.Win32.Registry.GetValue(
                @"HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize",
                "AppsUseLightTheme",
                1);
            return value is int light && light == 0;
        }
    }

    public enum TextKey
    {
        History,
        CopyFirstResult,
        CopyResult,
        CurrentClipboard,
        CopyOriginal,
        Paused,
        Waiting,
        EmptyHint,
        RefreshHistory,
        Quit,
        ClearHistory,
        NoHistory,
        Settings,
        Language,
        Chinese,
        English,
        Theme,
        SystemWord,
        LightWord,
        DarkWord,
        General,
        HistoryRetention,
        Unlimited,
        RetentionDaysValue,
        Overlay,
        ShowOverlay,
        OverlayDuration,
        SecondsValue,
        Shortcut,
        EnableHistoryShortcut,
        HistoryShortcut,
        ClickToRecordShortcut,
        SearchParsers,
        EnabledParsersCount,
        ShowsOverlay,
        HistoryOnly,
        NoMatchingParsers,
        Parsers,
        StartAtLogin,
        Pause,
        Resume,
        CopyHistoryResult,
        Copied,
        OpenSettings,
        Close,
        Description,
        Examples,
        ClipboardContent,
        ExpectedOutput,
        All,
        ContentKind,
        TimeRange,
        LastDays,
        ParserCategory,
        SearchHistory,
        NoMatchingHistory,
        HistoryCount,
        HistoryOriginal,
        HistoryParsed,
        KindText,
        KindImage,
        KindFile,
        Pinned,
        Pin,
        Unpin,
        Delete,
        DeleteHelp,
        ClearHistoryPrompt,
        Cancel,
        Clear,
        PasteOriginal,
        PasteResult,
        SelectHint,
        SwitchPaneHint,
        Today,
        Yesterday,
        JustNow,
        CharacterCount,
        SelectHistoryEntry,
        NoParsedResults,
        PreviewUnavailable,
        NoPreviewForBinary,
        Details,
        Monitoring,
        PausedBanner,
        CategoryCustom,
        CategoryGenerator,
        CategoryIdentifier,
        CategoryNetwork,
        CategoryTime,
        CategoryDataFormat,
        CategoryText,
        Updates,
        AutomaticallyCheckForUpdates,
        CheckForUpdates,
        CurrentVersion,
        UpToDate,
        CheckingForUpdates,
        DownloadingUpdate,
        UpdateAvailable,
        UpdateChecksumMissing,
        OpenReleasePage,
        UpdateFailed
    }

    public class AppPreferences
    {
        public AppLanguage Language { get; set; } = AppLanguage.Zh;
        public AppTheme Theme { get; set; } = AppTheme.System;
        public int HistoryRetentionDays { get; set; }
        public bool OverlayEnabled { get; set; } = true;
        public int OverlaySeconds { get; set; } = 5;
        public bool HistoryShortcutEnabled { get; set; }
        public string HistoryShortcut { get; set; } = "Ctrl+Alt+H";
        public bool AutomaticallyCheckForUpdates { get; set; } = true;
        public DateTime? LastUpdateCheckUtc { get; set; }
        public HashSet<string> DisabledParserNames { get; set; } = new HashSet<string>();
        public HashSet<string> SilentParserNames { get; set; } = new HashSet<string>();

        private readonly string _filePath;
        private static readonly object _lock = new object();

        public AppPreferences()
        {
            string userProfile = Environment.GetFolderPath(Environment.SpecialFolder.UserProfile);
            _filePath = Path.Combine(userProfile, ".config", "mcga", "preferences.json");
            Load();
        }

        public bool IsParserEnabled(string name)
        {
            return !DisabledParserNames.Contains(name);
        }

        public void SetParserEnabled(string name, bool enabled)
        {
            if (enabled)
            {
                DisabledParserNames.Remove(name);
            }
            else
            {
                DisabledParserNames.Add(name);
            }
            Save();
        }

        public bool IsParserOverlayEnabled(string name)
        {
            return !SilentParserNames.Contains(name);
        }

        public void SetParserOverlayEnabled(string name, bool enabled)
        {
            if (enabled)
            {
                SilentParserNames.Remove(name);
            }
            else
            {
                SilentParserNames.Add(name);
            }
            Save();
        }

        public HashSet<string> EnabledParserNames(List<string> allNames)
        {
            var set = new HashSet<string>();
            foreach (var name in allNames)
            {
                if (IsParserEnabled(name))
                {
                    set.Add(name);
                }
            }
            return set;
        }

        public string Text(TextKey key)
        {
            return Language == AppLanguage.Zh ? GetZh(key) : GetEn(key);
        }

        public string Format(TextKey key, params object[] values)
        {
            return string.Format(Text(key), values);
        }

        private void Load()
        {
            lock (_lock)
            {
                if (!File.Exists(_filePath)) return;
                try
                {
                    string json = File.ReadAllText(_filePath);
                    var data = JsonSerializer.Deserialize<AppPreferencesData>(json);
                    if (data != null)
                    {
                        Language = Enum.TryParse<AppLanguage>(data.Language, true, out var lang) ? lang : AppLanguage.Zh;
                        Theme = Enum.TryParse<AppTheme>(data.Theme, true, out var th) ? th : AppTheme.System;
                        HistoryRetentionDays = Math.Max(data.HistoryRetentionDays, 0);
                        OverlayEnabled = data.OverlayEnabled ?? true;
                        OverlaySeconds = Math.Clamp(data.OverlaySeconds ?? 5, 1, 60);
                        HistoryShortcutEnabled = data.HistoryShortcutEnabled ?? false;
                        HistoryShortcut = string.IsNullOrWhiteSpace(data.HistoryShortcut)
                            ? "Ctrl+Alt+H"
                            : data.HistoryShortcut;
                        AutomaticallyCheckForUpdates = data.AutomaticallyCheckForUpdates ?? true;
                        LastUpdateCheckUtc = DateTime.TryParse(
                            data.LastUpdateCheckUtc,
                            CultureInfo.InvariantCulture,
                            DateTimeStyles.RoundtripKind,
                            out var lastUpdateCheck)
                            ? lastUpdateCheck.ToUniversalTime()
                            : null;
                        DisabledParserNames = data.DisabledParserNames != null 
                            ? new HashSet<string>(data.DisabledParserNames) 
                            : new HashSet<string>();
                        SilentParserNames = data.SilentParserNames != null
                            ? new HashSet<string>(data.SilentParserNames)
                            : new HashSet<string>();
                    }
                }
                catch
                {
                    // Fallback to defaults
                }
            }
        }

        public void Save()
        {
            lock (_lock)
            {
                try
                {
                    string dir = Path.GetDirectoryName(_filePath)!;
                    if (!Directory.Exists(dir))
                    {
                        Directory.CreateDirectory(dir);
                    }
                    var data = new AppPreferencesData
                    {
                        Language = Language.ToString(),
                        Theme = Theme.ToString(),
                        HistoryRetentionDays = HistoryRetentionDays,
                        OverlayEnabled = OverlayEnabled,
                        OverlaySeconds = OverlaySeconds,
                        HistoryShortcutEnabled = HistoryShortcutEnabled,
                        HistoryShortcut = HistoryShortcut,
                        AutomaticallyCheckForUpdates = AutomaticallyCheckForUpdates,
                        LastUpdateCheckUtc = LastUpdateCheckUtc?.ToString("O", CultureInfo.InvariantCulture),
                        DisabledParserNames = new List<string>(DisabledParserNames),
                        SilentParserNames = new List<string>(SilentParserNames)
                    };
                    string json = JsonSerializer.Serialize(data, new JsonSerializerOptions { WriteIndented = true });
                    File.WriteAllText(_filePath, json);
                }
                catch
                {
                    // Best effort
                }
            }
        }

        private string GetZh(TextKey key) => key switch
        {
            TextKey.History => "历史",
            TextKey.CopyFirstResult => "复制第一条结果",
            TextKey.CopyResult => "复制解析结果",
            TextKey.CurrentClipboard => "当前剪切板",
            TextKey.CopyOriginal => "复制原文",
            TextKey.Paused => "已暂停监听",
            TextKey.Waiting => "等待剪切板内容",
            TextKey.EmptyHint => "复制可解析内容后会在这里显示。",
            TextKey.RefreshHistory => "刷新历史",
            TextKey.Quit => "退出",
            TextKey.ClearHistory => "清空历史",
            TextKey.NoHistory => "暂无历史",
            TextKey.Settings => "设置",
            TextKey.Language => "语言",
            TextKey.Chinese => "中文",
            TextKey.English => "英文",
            TextKey.Theme => "主题",
            TextKey.SystemWord => "跟随系统",
            TextKey.LightWord => "浅色",
            TextKey.DarkWord => "深色",
            TextKey.General => "通用",
            TextKey.HistoryRetention => "历史保留时间",
            TextKey.Unlimited => "不限制时间",
            TextKey.RetentionDaysValue => "保留 {0} 天",
            TextKey.Overlay => "浮层",
            TextKey.ShowOverlay => "复制后弹出解析浮层",
            TextKey.OverlayDuration => "浮层停留时间",
            TextKey.SecondsValue => "{0} 秒",
            TextKey.Shortcut => "快捷键",
            TextKey.EnableHistoryShortcut => "启用历史快捷键",
            TextKey.HistoryShortcut => "历史快捷键",
            TextKey.ClickToRecordShortcut => "点击后按下快捷键",
            TextKey.SearchParsers => "搜索名称、说明或示例",
            TextKey.EnabledParsersCount => "已启用 {0} / {1}",
            TextKey.ShowsOverlay => "匹配时弹出浮层",
            TextKey.HistoryOnly => "只记历史，不弹浮层",
            TextKey.NoMatchingParsers => "没有匹配的解析器",
            TextKey.Parsers => "解析器",
            TextKey.StartAtLogin => "开机自启动",
            TextKey.Pause => "暂停监听",
            TextKey.Resume => "继续监听",
            TextKey.CopyHistoryResult => "复制这条历史结果",
            TextKey.Copied => "已复制",
            TextKey.OpenSettings => "打开设置",
            TextKey.Close => "关闭",
            TextKey.Description => "说明",
            TextKey.Examples => "示例",
            TextKey.ClipboardContent => "剪切板内容",
            TextKey.ExpectedOutput => "预期输出",
            TextKey.All => "全部",
            TextKey.ContentKind => "类型",
            TextKey.TimeRange => "时间",
            TextKey.LastDays => "近 {0} 天",
            TextKey.ParserCategory => "解析分类",
            TextKey.SearchHistory => "搜索原文或解析结果",
            TextKey.NoMatchingHistory => "没有匹配的历史",
            TextKey.HistoryCount => "{0} 条记录",
            TextKey.HistoryOriginal => "原始内容",
            TextKey.HistoryParsed => "解析结果",
            TextKey.KindText => "文本",
            TextKey.KindImage => "图片",
            TextKey.KindFile => "文件",
            TextKey.Pinned => "置顶",
            TextKey.Pin => "置顶",
            TextKey.Unpin => "取消置顶",
            TextKey.Delete => "删除",
            TextKey.DeleteHelp => "删除 Ctrl+Backspace",
            TextKey.ClearHistoryPrompt => "清空 {0} 条历史？",
            TextKey.Cancel => "取消",
            TextKey.Clear => "清空",
            TextKey.PasteOriginal => "粘贴原文",
            TextKey.PasteResult => "粘贴结果",
            TextKey.SelectHint => "选择",
            TextKey.SwitchPaneHint => "原文 / 结果",
            TextKey.Today => "今天",
            TextKey.Yesterday => "昨天",
            TextKey.JustNow => "刚刚",
            TextKey.CharacterCount => "{0} 字符",
            TextKey.SelectHistoryEntry => "选择左侧历史后查看解析结果。",
            TextKey.NoParsedResults => "无解析结果",
            TextKey.PreviewUnavailable => "预览不可用",
            TextKey.NoPreviewForBinary => "此文件类型不预览。",
            TextKey.Details => "详细信息",
            TextKey.Monitoring => "监听中",
            TextKey.PausedBanner => "已暂停监听剪切板，新复制的内容不会解析，也不会记入历史。",
            TextKey.CategoryCustom => "自定义命令",
            TextKey.CategoryGenerator => "生成器",
            TextKey.CategoryIdentifier => "标识与编号",
            TextKey.CategoryNetwork => "网络",
            TextKey.CategoryTime => "时间",
            TextKey.CategoryDataFormat => "数据格式",
            TextKey.CategoryText => "文本与编码",
            TextKey.Updates => "更新",
            TextKey.AutomaticallyCheckForUpdates => "自动检查更新",
            TextKey.CheckForUpdates => "检查更新",
            TextKey.CurrentVersion => "当前版本 {0}",
            TextKey.UpToDate => "已是最新版本",
            TextKey.CheckingForUpdates => "正在检查更新…",
            TextKey.DownloadingUpdate => "正在下载更新…",
            TextKey.UpdateAvailable => "有新版本 {0}",
            TextKey.UpdateChecksumMissing => "该版本未提供 SHA-256 校验，请手动下载。",
            TextKey.OpenReleasePage => "打开发布页",
            TextKey.UpdateFailed => "更新失败：{0}",
            _ => ""
        };

        private string GetEn(TextKey key) => key switch
        {
            TextKey.History => "History",
            TextKey.CopyFirstResult => "Copy first result",
            TextKey.CopyResult => "Copy result",
            TextKey.CurrentClipboard => "Current clipboard",
            TextKey.CopyOriginal => "Copy original",
            TextKey.Paused => "Paused",
            TextKey.Waiting => "Waiting for clipboard",
            TextKey.EmptyHint => "Copy supported content to show parsed results here.",
            TextKey.RefreshHistory => "Refresh history",
            TextKey.Quit => "Quit",
            TextKey.ClearHistory => "Clear history",
            TextKey.NoHistory => "No history",
            TextKey.Settings => "Settings",
            TextKey.Language => "Language",
            TextKey.Chinese => "Chinese",
            TextKey.English => "English",
            TextKey.Theme => "Theme",
            TextKey.SystemWord => "System",
            TextKey.LightWord => "Light",
            TextKey.DarkWord => "Dark",
            TextKey.General => "General",
            TextKey.HistoryRetention => "History retention",
            TextKey.Unlimited => "Unlimited",
            TextKey.RetentionDaysValue => "Keep for {0} days",
            TextKey.Overlay => "Overlay",
            TextKey.ShowOverlay => "Show results after copying",
            TextKey.OverlayDuration => "Overlay stays for",
            TextKey.SecondsValue => "{0} seconds",
            TextKey.Shortcut => "Shortcut",
            TextKey.EnableHistoryShortcut => "Enable history shortcut",
            TextKey.HistoryShortcut => "History shortcut",
            TextKey.ClickToRecordShortcut => "Click and press a shortcut",
            TextKey.SearchParsers => "Search names, descriptions, or examples",
            TextKey.EnabledParsersCount => "{0} of {1} enabled",
            TextKey.ShowsOverlay => "Shows the overlay when it matches",
            TextKey.HistoryOnly => "Keeps results in history only",
            TextKey.NoMatchingParsers => "No matching parsers",
            TextKey.Parsers => "Parsers",
            TextKey.StartAtLogin => "Start at login",
            TextKey.Pause => "Pause",
            TextKey.Resume => "Resume",
            TextKey.CopyHistoryResult => "Copy this history result",
            TextKey.Copied => "Copied",
            TextKey.OpenSettings => "Open settings",
            TextKey.Close => "Close",
            TextKey.Description => "Description",
            TextKey.Examples => "Examples",
            TextKey.ClipboardContent => "Clipboard content",
            TextKey.ExpectedOutput => "Expected output",
            TextKey.All => "All",
            TextKey.ContentKind => "Type",
            TextKey.TimeRange => "Time",
            TextKey.LastDays => "{0} days",
            TextKey.ParserCategory => "Parser category",
            TextKey.SearchHistory => "Search original or parsed content",
            TextKey.NoMatchingHistory => "No matching history",
            TextKey.HistoryCount => "{0} items",
            TextKey.HistoryOriginal => "Original",
            TextKey.HistoryParsed => "Parsed",
            TextKey.KindText => "Text",
            TextKey.KindImage => "Image",
            TextKey.KindFile => "File",
            TextKey.Pinned => "Pinned",
            TextKey.Pin => "Pin",
            TextKey.Unpin => "Unpin",
            TextKey.Delete => "Delete",
            TextKey.DeleteHelp => "Delete Ctrl+Backspace",
            TextKey.ClearHistoryPrompt => "Clear {0} items?",
            TextKey.Cancel => "Cancel",
            TextKey.Clear => "Clear",
            TextKey.PasteOriginal => "Paste original",
            TextKey.PasteResult => "Paste result",
            TextKey.SelectHint => "Select",
            TextKey.SwitchPaneHint => "Original / Results",
            TextKey.Today => "Today",
            TextKey.Yesterday => "Yesterday",
            TextKey.JustNow => "Just now",
            TextKey.CharacterCount => "{0} characters",
            TextKey.SelectHistoryEntry => "Select a history item on the left to view parsed results.",
            TextKey.NoParsedResults => "No parsed results",
            TextKey.PreviewUnavailable => "Preview unavailable",
            TextKey.NoPreviewForBinary => "Preview is disabled for this file type.",
            TextKey.Details => "Details",
            TextKey.Monitoring => "Monitoring",
            TextKey.PausedBanner => "Clipboard monitoring is paused. New copies are not parsed or saved to history.",
            TextKey.CategoryCustom => "Custom commands",
            TextKey.CategoryGenerator => "Generators",
            TextKey.CategoryIdentifier => "Identifiers & numbers",
            TextKey.CategoryNetwork => "Network",
            TextKey.CategoryTime => "Time",
            TextKey.CategoryDataFormat => "Data formats",
            TextKey.CategoryText => "Text & encoding",
            TextKey.Updates => "Updates",
            TextKey.AutomaticallyCheckForUpdates => "Check for updates automatically",
            TextKey.CheckForUpdates => "Check for updates",
            TextKey.CurrentVersion => "Version {0}",
            TextKey.UpToDate => "Up to date",
            TextKey.CheckingForUpdates => "Checking for updates…",
            TextKey.DownloadingUpdate => "Downloading update…",
            TextKey.UpdateAvailable => "Version {0} is available",
            TextKey.UpdateChecksumMissing => "This release has no SHA-256 checksum; download it manually.",
            TextKey.OpenReleasePage => "Open release page",
            TextKey.UpdateFailed => "Update failed: {0}",
            _ => ""
        };
    }

    internal class AppPreferencesData
    {
        public string Language { get; set; } = "Zh";
        public string Theme { get; set; } = "System";
        public int HistoryRetentionDays { get; set; }
        public bool? OverlayEnabled { get; set; }
        public int? OverlaySeconds { get; set; }
        public bool? HistoryShortcutEnabled { get; set; }
        public string? HistoryShortcut { get; set; }
        public bool? AutomaticallyCheckForUpdates { get; set; }
        public string? LastUpdateCheckUtc { get; set; }
        public List<string>? DisabledParserNames { get; set; }
        public List<string>? SilentParserNames { get; set; }
    }
}
