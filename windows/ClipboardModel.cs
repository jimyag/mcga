using System;
using System.Collections.Generic;
using System.ComponentModel;
using System.IO;
using System.Linq;
using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Media.Imaging;
using System.Windows.Threading;
using MCGA.MCGACore;

namespace MCGA
{
    public enum ClipboardPayloadKind
    {
        Text,
        File,
        Image
    }

    public sealed class ClipboardPayload
    {
        public ClipboardPayloadKind Kind { get; }
        public string Value { get; }

        private ClipboardPayload(ClipboardPayloadKind kind, string value)
        {
            Kind = kind;
            Value = value;
        }

        public static ClipboardPayload Text(string value) => new ClipboardPayload(ClipboardPayloadKind.Text, value);
        public static ClipboardPayload File(string path) => new ClipboardPayload(ClipboardPayloadKind.File, path);
        public static ClipboardPayload Image(string path) => new ClipboardPayload(ClipboardPayloadKind.Image, path);
    }

    public class ClipboardModel : INotifyPropertyChanged
    {
        private bool _isPaused;
        private string _currentContent = "";
        private List<ParseResult> _results = new List<ParseResult>();
        private List<HistoryEntry> _history = new List<HistoryEntry>();
        private DateTime? _lastUpdated;
        private string? _copyNotice;

        public bool IsPaused
        {
            get => _isPaused;
            set => SetProperty(ref _isPaused, value);
        }

        public string CurrentContent
        {
            get => _currentContent;
            set => SetProperty(ref _currentContent, value);
        }

        public List<ParseResult> Results
        {
            get => _results;
            set => SetProperty(ref _results, value);
        }

        public List<HistoryEntry> History
        {
            get => _history;
            set => SetProperty(ref _history, value);
        }

        public DateTime? LastUpdated
        {
            get => _lastUpdated;
            set => SetProperty(ref _lastUpdated, value);
        }

        public string? CopyNotice
        {
            get => _copyNotice;
            set => SetProperty(ref _copyNotice, value);
        }

        public Action<string, List<ParseResult>>? OnNewResults { get; set; }

        private ParserEngine _engine = new ParserEngine();
        private DateTime _customParserConfigDate = CustomParserConfigDate();
        private readonly AppPreferences _preferences;
        private readonly DispatcherTimer _timer;

        private uint _lastSequence;
        private string _previousContent = "";
        private long _parseGeneration;
        private IntPtr _pasteTargetWindow;

        [DllImport("user32.dll")]
        private static extern uint GetClipboardSequenceNumber();

        [DllImport("user32.dll")]
        private static extern IntPtr GetForegroundWindow();

        [DllImport("user32.dll")]
        [return: MarshalAs(UnmanagedType.Bool)]
        private static extern bool SetForegroundWindow(IntPtr hWnd);

        [DllImport("user32.dll", CharSet = CharSet.Unicode)]
        private static extern int GetClassName(IntPtr hWnd, StringBuilder className, int maxCount);

        [DllImport("user32.dll")]
        private static extern void keybd_event(byte virtualKey, byte scanCode, uint flags, UIntPtr extraInfo);

        private const byte VkControl = 0x11;
        private const byte VkV = 0x56;
        private const uint KeyUp = 0x0002;

        public List<string> ParserNames => _engine.ParserNames;
        public List<ParserInfo> ParserInfos => _engine.ParserInfos;

        public ClipboardModel(AppPreferences preferences)
        {
            _preferences = preferences;
            _lastSequence = GetClipboardSequenceNumber();
            AppLogger.Info($"ClipboardModel created. InitialSequence={_lastSequence}");

            _timer = new DispatcherTimer(DispatcherPriority.Background)
            {
                Interval = TimeSpan.FromMilliseconds(500)
            };
            _timer.Tick += (s, e) => PollClipboard();
        }

        public void Start()
        {
            AppLogger.Info("ClipboardModel.Start called");
            RefreshHistory();
            _timer.Start();
            AppLogger.Info("Clipboard polling timer started");
        }

        public void ReloadParsersIfConfigChanged()
        {
            DateTime modified = CustomParserConfigDate();
            if (modified == _customParserConfigDate) return;
            _customParserConfigDate = modified;
            _engine = new ParserEngine();
            AppLogger.Info("Custom parser configuration reloaded");
        }

        public void TogglePaused()
        {
            IsPaused = !IsPaused;
        }

        public void CapturePasteTarget()
        {
            IntPtr foreground = GetForegroundWindow();
            if (foreground == IntPtr.Zero || IsShellWindow(foreground)) return;
            _pasteTargetWindow = foreground;
        }

        public void ClearHistory()
        {
            Task.Run(async () =>
            {
                await HistoryStore.Shared.ClearAsync();
                RefreshHistory();
            });
        }

        public void RefreshHistory()
        {
            Task.Run(async () =>
            {
                try
                {
                    var entries = await HistoryStore.Shared.GetAllRecentAsync();
                    Application.Current.Dispatcher.Invoke(() => History = entries);
                    AppLogger.Info($"History refreshed. EntryCount={entries.Count}");
                }
                catch (Exception ex)
                {
                    AppLogger.Error("RefreshHistory failed", ex);
                }
            });
        }

        public void PromoteHistoryEntry(ulong id)
        {
            AppLogger.Info($"Promoting history entry. Id={id}");
            Task.Run(async () =>
            {
                await HistoryStore.Shared.PromoteAsync(id);
                RefreshHistory();
            });
        }

        public void SetPinned(ulong id, bool pinned)
        {
            AppLogger.Info($"Setting history pin. Id={id}, Pinned={pinned}");
            Task.Run(async () =>
            {
                await HistoryStore.Shared.SetPinnedAsync(id, pinned);
                RefreshHistory();
            });
        }

        public void DeleteHistoryEntry(ulong id)
        {
            AppLogger.Info($"Deleting history entry. Id={id}");
            Task.Run(async () =>
            {
                await HistoryStore.Shared.DeleteAsync(id);
                RefreshHistory();
            });
        }

        public ParserCategory CategoryFor(string parserName)
        {
            return _engine.CategoryFor(parserName);
        }

        public string ContentFor(HistoryResult result)
        {
            return _engine.ContentFor(result.ParserName, result.Parsed, result.Details);
        }

        public string ContentFor(ParseResult result)
        {
            return _engine.ContentFor(result.ParserName, result.Parsed, result.Details);
        }

        public bool Copy(string value, bool parseAndRecord = false)
        {
            return Copy(ClipboardPayload.Text(value), parseAndRecord);
        }

        public void CopyHistoryOriginal(HistoryEntry entry)
        {
            PromoteHistoryEntry(entry.Id);
            Copy(OriginalPayload(entry));
        }

        public void CopyHistoryResult(HistoryEntry entry, HistoryResult result)
        {
            PromoteHistoryEntry(entry.Id);
            Copy(ClipboardPayload.Text(ContentFor(result)));
        }

        public void PasteHistoryOriginal(HistoryEntry entry)
        {
            PromoteHistoryEntry(entry.Id);
            Paste(OriginalPayload(entry));
        }

        public void PasteHistoryResult(HistoryEntry entry, HistoryResult result)
        {
            PromoteHistoryEntry(entry.Id);
            Paste(ClipboardPayload.Text(ContentFor(result)));
        }

        public ClipboardPayload OriginalPayload(HistoryEntry entry)
        {
            if (entry.OriginalContent != null)
            {
                return ClipboardPayload.Text(entry.OriginalContent);
            }
            if (!string.IsNullOrEmpty(entry.Attachment?.FilePath))
            {
                return ClipboardPayload.File(entry.Attachment.FilePath);
            }
            if (entry.Kind == HistoryContentKind.Image)
            {
                string? path = entry.Attachment?.OriginalAssetPath ?? entry.Attachment?.AssetPath;
                if (!string.IsNullOrEmpty(path) && File.Exists(path))
                {
                    return ClipboardPayload.Image(path);
                }
            }
            return ClipboardPayload.Text(entry.OriginalPreview);
        }

        public ClipboardPayload ParsedOrPreviewPayload(HistoryEntry entry, HistoryResult? result)
        {
            if (result != null)
            {
                return ClipboardPayload.Text(ContentFor(result));
            }
            if (!string.IsNullOrEmpty(entry.Attachment?.TextPreview))
            {
                return ClipboardPayload.Text(entry.Attachment.TextPreview);
            }
            if (!string.IsNullOrEmpty(entry.Attachment?.FilePath))
            {
                return ClipboardPayload.File(entry.Attachment.FilePath);
            }
            if (entry.Kind == HistoryContentKind.Image)
            {
                string? path = entry.Attachment?.OriginalAssetPath ?? entry.Attachment?.AssetPath;
                if (!string.IsNullOrEmpty(path) && File.Exists(path))
                {
                    return ClipboardPayload.Image(path);
                }
            }
            return ClipboardPayload.Text(entry.OriginalPreview);
        }

        public void Paste(ClipboardPayload payload)
        {
            if (!Copy(payload)) return;
            IntPtr target = _pasteTargetWindow;
            if (target == IntPtr.Zero) return;

            Application.Current.Dispatcher.BeginInvoke(DispatcherPriority.ApplicationIdle, new Action(() =>
            {
                SetForegroundWindow(target);
                keybd_event(VkControl, 0, 0, UIntPtr.Zero);
                keybd_event(VkV, 0, 0, UIntPtr.Zero);
                keybd_event(VkV, 0, KeyUp, UIntPtr.Zero);
                keybd_event(VkControl, 0, KeyUp, UIntPtr.Zero);
            }));
        }

        public bool Copy(ClipboardPayload payload, bool parseAndRecord = false)
        {
            bool copied = false;
            try
            {
                var data = new DataObject();
                switch (payload.Kind)
                {
                    case ClipboardPayloadKind.Text:
                        data.SetData(DataFormats.UnicodeText, payload.Value);
                        data.SetData(DataFormats.Text, payload.Value);
                        break;
                    case ClipboardPayloadKind.File:
                        var files = new System.Collections.Specialized.StringCollection { payload.Value };
                        data.SetFileDropList(files);
                        break;
                    case ClipboardPayloadKind.Image:
                        var image = BitmapFrame.Create(
                            new Uri(payload.Value, UriKind.Absolute),
                            BitmapCreateOptions.PreservePixelFormat,
                            BitmapCacheOption.OnLoad);
                        data.SetImage(image);
                        break;
                }
                Clipboard.SetDataObject(data, true);
                _lastSequence = GetClipboardSequenceNumber();
                copied = true;
            }
            catch (Exception ex)
            {
                AppLogger.Error("Clipboard copy failed", ex);
            }
            if (!copied) return false;

            if (parseAndRecord
                && payload.Kind == ClipboardPayloadKind.Text
                && !IsPaused
                && payload.Value != _currentContent)
            {
                ParseText(payload.Value);
            }

            if (payload.Kind == ClipboardPayloadKind.Text)
            {
                CurrentContent = payload.Value;
                _previousContent = payload.Value;
            }
            else
            {
                CurrentContent = "";
            }
            ShowCopyNotice();
            return true;
        }

        private void ShowCopyNotice()
        {
            CopyNotice = _preferences.Text(TextKey.Copied);
            Task.Run(async () =>
            {
                await Task.Delay(1400);
                try
                {
                    Application.Current.Dispatcher.Invoke(() =>
                    {
                        if (CopyNotice == _preferences.Text(TextKey.Copied))
                        {
                            CopyNotice = null;
                        }
                    });
                }
                catch (Exception ex)
                {
                    AppLogger.Error("Copy notice cleanup failed", ex);
                }
            });
        }

        private void PollClipboard()
        {
            if (IsPaused) return;
            ReloadParsersIfConfigChanged();

            uint currentSequence = GetClipboardSequenceNumber();
            if (currentSequence == _lastSequence) return;
            _lastSequence = currentSequence;
            RememberExternalForeground();

            try
            {
                var data = Clipboard.GetDataObject();
                if (data == null) return;

                if (data.GetDataPresent(DataFormats.FileDrop, true)
                    && data.GetData(DataFormats.FileDrop, true) is string[] files
                    && files.Length > 0)
                {
                    AppendFileHistory(files);
                    return;
                }

                string? text = data.GetDataPresent(DataFormats.UnicodeText, true)
                    ? data.GetData(DataFormats.UnicodeText, true) as string
                    : data.GetDataPresent(DataFormats.Text, true)
                        ? data.GetData(DataFormats.Text, true) as string
                        : null;

                var image = ReadClipboardImage(data);
                if (ShouldPreferImage(text, data, image.Bitmap))
                {
                    if (image.Bitmap != null)
                    {
                        AppendImageHistory(image.Bytes, image.Bitmap);
                    }
                    return;
                }

                if (string.IsNullOrEmpty(text) || text == CurrentContent) return;
                ParseText(text);
            }
            catch (Exception ex)
            {
                AppLogger.Error($"Clipboard read failed; skipping sequence {currentSequence}", ex);
            }
        }

        private void ParseText(string content)
        {
            long generation = ++_parseGeneration;
            string previous = _previousContent;
            _previousContent = content;
            CurrentContent = content;
            var enabledParsers = _preferences.EnabledParserNames(_engine.ParserNames);

            Task.Run(() =>
            {
                try
                {
                    AppLogger.Info($"Parsing clipboard content. ContentLength={content.Length}, EnabledParserCount={enabledParsers.Count}");
                    var parsed = _engine.ParseAll(content, previous, enabledParsers);
                    AppLogger.Info($"Parsing completed. ResultCount={parsed.Count}");

                    Application.Current.Dispatcher.Invoke(() =>
                    {
                        if (generation == _parseGeneration)
                        {
                            Results = parsed;
                            LastUpdated = DateTime.Now;
                            if (parsed.Count > 0)
                            {
                                OnNewResults?.Invoke(content, parsed);
                            }
                        }
                    });

                    Task.Run(async () =>
                    {
                        try
                        {
                            await HistoryStore.Shared.AppendTextAsync(content, parsed);
                            RefreshHistory();
                        }
                        catch (Exception ex)
                        {
                            AppLogger.Error("History append failed", ex);
                        }
                    });
                }
                catch (Exception ex)
                {
                    AppLogger.Error("Clipboard parsing task failed", ex);
                }
            });
        }

        private void AppendImageHistory(byte[]? bytes, BitmapSource bitmap)
        {
            _parseGeneration++;
            CurrentContent = "";
            var frozen = CloneFrozen(bitmap);
            string directory = HistoryStore.Shared.AssetsDirectory;

            Task.Run(async () =>
            {
                try
                {
                    var saved = HistoryAssets.SaveClipboardImage(bytes, frozen, directory);
                    if (saved == null) return;
                    await HistoryStore.Shared.AppendAttachmentAsync(
                        HistoryContentKind.Image,
                        $"Image {saved.PixelWidth} x {saved.PixelHeight}",
                        new HistoryAttachment
                        {
                            PreviewKind = HistoryPreviewKind.Image,
                            AssetPath = saved.PreviewPath,
                            OriginalAssetPath = saved.OriginalPath,
                            FileType = "Image",
                            ImageWidth = saved.PixelWidth,
                            ImageHeight = saved.PixelHeight
                        });
                    RefreshHistory();
                }
                catch (Exception ex)
                {
                    AppLogger.Error("Image history append failed", ex);
                }
            });
        }

        private void AppendFileHistory(IEnumerable<string> paths)
        {
            _parseGeneration++;
            CurrentContent = "";
            string directory = HistoryStore.Shared.AssetsDirectory;
            var filePaths = paths.Where(path => File.Exists(path) || Directory.Exists(path)).ToList();

            Task.Run(async () =>
            {
                try
                {
                    foreach (string path in filePaths)
                    {
                        var attachment = HistoryAssets.DescribeFile(path, directory);
                        await HistoryStore.Shared.AppendAttachmentAsync(
                            HistoryContentKind.File,
                            $"{attachment.FileName}\n{path}",
                            attachment);
                    }
                    RefreshHistory();
                }
                catch (Exception ex)
                {
                    AppLogger.Error("File history append failed", ex);
                }
            });
        }

        private static bool ShouldPreferImage(string? text, IDataObject data, BitmapSource? bitmap)
        {
            if (bitmap == null) return false;
            if (string.IsNullOrEmpty(text)) return true;
            string trimmed = text.Trim();
            if (trimmed.Length == 0) return true;
            if (trimmed.Any(char.IsWhiteSpace)) return false;
            if (!Uri.TryCreate(trimmed, UriKind.Absolute, out var uri)) return false;
            if (!new[] { "http", "https", "file", "data", "blob" }.Contains(uri.Scheme, StringComparer.OrdinalIgnoreCase))
            {
                return false;
            }
            return data.GetDataPresent(DataFormats.Bitmap, true);
        }

        private void RememberExternalForeground()
        {
            IntPtr foreground = GetForegroundWindow();
            if (foreground != IntPtr.Zero && !IsShellWindow(foreground))
            {
                _pasteTargetWindow = foreground;
            }
        }

        private static bool IsShellWindow(IntPtr window)
        {
            var className = new StringBuilder(256);
            if (GetClassName(window, className, className.Capacity) == 0) return false;
            string value = className.ToString();
            return value is "Shell_TrayWnd"
                or "Shell_SecondaryTrayWnd"
                or "NotifyIconOverflowWindow"
                or "TaskListThumbnailWnd"
                or "Progman"
                or "WorkerW";
        }

        private static (byte[]? Bytes, BitmapSource? Bitmap) ReadClipboardImage(IDataObject data)
        {
            try
            {
                object? png = data.GetDataPresent("PNG", true) ? data.GetData("PNG", true) : null;
                if (png is MemoryStream stream)
                {
                    byte[] bytes = stream.ToArray();
                    var bitmap = DecodeBitmap(bytes);
                    if (bitmap != null) return (bytes, bitmap);
                }
                if (png is byte[] raw)
                {
                    var bitmap = DecodeBitmap(raw);
                    if (bitmap != null) return (raw, bitmap);
                }

                if (data.GetDataPresent(DataFormats.Bitmap, true)
                    && data.GetData(DataFormats.Bitmap, true) is BitmapSource source)
                {
                    return (null, CloneFrozen(source));
                }

                var image = Clipboard.GetImage();
                return image == null ? (null, null) : (null, CloneFrozen(image));
            }
            catch
            {
                return (null, null);
            }
        }

        private static BitmapSource? DecodeBitmap(byte[] bytes)
        {
            try
            {
                using var stream = new MemoryStream(bytes);
                var bitmap = BitmapFrame.Create(stream, BitmapCreateOptions.PreservePixelFormat, BitmapCacheOption.OnLoad);
                bitmap.Freeze();
                return bitmap;
            }
            catch
            {
                return null;
            }
        }

        private static BitmapSource CloneFrozen(BitmapSource bitmap)
        {
            var clone = bitmap.Clone();
            clone.Freeze();
            return clone;
        }

        private static DateTime CustomParserConfigDate()
        {
            try
            {
                string path = Path.Combine(
                    Environment.GetFolderPath(Environment.SpecialFolder.UserProfile),
                    ".config",
                    "mcga",
                    "custom_parsers.json");
                return File.Exists(path) ? File.GetLastWriteTimeUtc(path) : DateTime.MinValue;
            }
            catch
            {
                return DateTime.MinValue;
            }
        }

        #region INotifyPropertyChanged
        public event PropertyChangedEventHandler? PropertyChanged;

        protected void OnPropertyChanged([CallerMemberName] string? propertyName = null)
        {
            PropertyChanged?.Invoke(this, new PropertyChangedEventArgs(propertyName));
        }

        protected bool SetProperty<T>(ref T storage, T value, [CallerMemberName] string? propertyName = null)
        {
            if (EqualityComparer<T>.Default.Equals(storage, value)) return false;
            storage = value;
            OnPropertyChanged(propertyName);
            return true;
        }
        #endregion
    }
}
