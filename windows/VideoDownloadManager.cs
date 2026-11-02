using System;
using System.Collections.Generic;
using System.ComponentModel;
using System.Diagnostics;
using System.Globalization;
using System.IO;
using System.Linq;
using System.Runtime.CompilerServices;
using System.Text.Json;
using System.Threading;
using System.Threading.Tasks;
using System.Windows;
using MCGA.MCGACore;

namespace MCGA
{
    public sealed class VideoInfo
    {
        public string Title { get; init; } = "Video";
        public string? Thumbnail { get; init; }
        public string? Stream { get; init; }
        public double? Duration { get; init; }
        public Dictionary<string, string> Headers { get; init; } = new Dictionary<string, string>();
    }

    public sealed class VideoResolution
    {
        public VideoInfo? Info { get; init; }
        public string Error { get; init; } = "";
        public bool Success => Info != null;
    }

    public sealed class VideoDownloadManager : INotifyPropertyChanged
    {
        public enum DownloadPhase
        {
            Preparing,
            Downloading,
            Processing,
            Completed,
            Failed,
            Cancelled
        }

        private readonly Dictionary<string, VideoResolution> _cache = new Dictionary<string, VideoResolution>();
        private readonly Dictionary<string, string?> _browserBySource = new Dictionary<string, string?>();
        private Process? _process;
        private CancellationTokenSource? _probeCancellation;
        private DownloadPhase? _phase;
        private double? _fraction;
        private string _filename = "";
        private double? _speed;
        private double? _eta;
        private string _error = "";
        private string _source = "";
        private string? _filePath;
        private string _lastError = "";

        public DownloadPhase? Phase { get => _phase; private set => SetProperty(ref _phase, value); }
        public double? Fraction { get => _fraction; private set => SetProperty(ref _fraction, value); }
        public string Filename { get => _filename; private set => SetProperty(ref _filename, value); }
        public double? Speed { get => _speed; private set => SetProperty(ref _speed, value); }
        public double? Eta { get => _eta; private set => SetProperty(ref _eta, value); }
        public string Error { get => _error; private set => SetProperty(ref _error, value); }
        public string Source { get => _source; private set => SetProperty(ref _source, value); }
        public string? FilePath { get => _filePath; private set => SetProperty(ref _filePath, value); }

        public bool IsRunning => Phase is DownloadPhase.Preparing or DownloadPhase.Downloading or DownloadPhase.Processing;
        public bool CanStart => _process == null;
        public string Destination { get; }

        public event PropertyChangedEventHandler? PropertyChanged;
        public event Action? StateChanged;

        public VideoDownloadManager()
        {
            Destination = Path.Combine(
                Environment.GetFolderPath(Environment.SpecialFolder.UserProfile),
                "Downloads");
        }

        public List<string> MissingTools => new[]
            {
                ("yt-dlp", FindTool("yt-dlp")),
                ("ffmpeg", FindTool("ffmpeg"))
            }
            .Where(item => item.Item2 == null)
            .Select(item => item.Item1)
            .ToList();

        public VideoResolution? Cached(string content)
        {
            return _cache.TryGetValue(content, out var resolution) ? resolution : null;
        }

        public async Task<VideoResolution> ResolveAsync(string content, string? browser = null, bool retry = false)
        {
            if (!retry && _cache.TryGetValue(content, out var cached)) return cached;
            string targetUrl = VideoDownloadParser.ExtractUrl(content) ?? content;
            string? ytDlp = FindTool("yt-dlp");
            if (ytDlp == null)
            {
                var missing = new VideoResolution { Error = "下载不可用：缺少 yt-dlp / Download unavailable: missing yt-dlp" };
                _cache[content] = missing;
                return missing;
            }

            _probeCancellation?.Cancel();
            _probeCancellation = new CancellationTokenSource(TimeSpan.FromSeconds(90));
            VideoResolution resolution;
            try
            {
                var psi = NewProcessStartInfo(ytDlp);
                foreach (string argument in new[]
                         {
                             "--ignore-config", "--no-playlist", "--skip-download", "--dump-single-json",
                             "--no-warnings", "--socket-timeout", "15", "--retries", "1"
                         })
                {
                    psi.ArgumentList.Add(argument);
                }
                if (ValidBrowser(browser)) psi.ArgumentList.Add("--cookies-from-browser");
                if (ValidBrowser(browser)) psi.ArgumentList.Add(browser!);
                psi.ArgumentList.Add("--");
                psi.ArgumentList.Add(targetUrl);

                using var process = new Process { StartInfo = psi };
                process.Start();
                var stdoutTask = process.StandardOutput.ReadToEndAsync();
                var stderrTask = process.StandardError.ReadToEndAsync();
                await process.WaitForExitAsync(_probeCancellation.Token);
                string stdout = await stdoutTask;
                string stderr = await stderrTask;
                if (process.ExitCode == 0 && stdout.Length <= 8 * 1024 * 1024)
                {
                    var info = DecodeInfo(stdout);
                    resolution = info == null
                        ? new VideoResolution { Error = "未解析到可播放的视频 / No playable video found" }
                        : new VideoResolution { Info = info };
                }
                else
                {
                    resolution = new VideoResolution
                    {
                        Error = string.IsNullOrWhiteSpace(stderr)
                            ? "未解析到可播放的视频 / No playable video found"
                            : stderr.Trim()
                    };
                }
            }
            catch (OperationCanceledException)
            {
                resolution = new VideoResolution { Error = "视频解析超时 / Video resolution timed out" };
            }
            catch (Exception ex)
            {
                resolution = new VideoResolution { Error = ex.Message };
            }
            finally
            {
                _probeCancellation?.Dispose();
                _probeCancellation = null;
            }

            if (resolution.Success)
            {
                _browserBySource[content] = browser;
            }
            _cache[content] = resolution;
            return resolution;
        }

        public void Start(string content, string? browser = null)
        {
            if (!CanStart) return;
            string? ytDlp = FindTool("yt-dlp");
            string? ffmpeg = FindTool("ffmpeg");
            if (ytDlp == null || ffmpeg == null)
            {
                Error = "下载不可用：缺少 " + string.Join(", ", MissingTools);
                Phase = DownloadPhase.Failed;
                StateChanged?.Invoke();
                return;
            }

            Source = content;
            Filename = "";
            Fraction = null;
            Speed = null;
            Eta = null;
            Error = "";
            _lastError = "";
            FilePath = null;
            Phase = DownloadPhase.Preparing;
            StateChanged?.Invoke();

            browser ??= _browserBySource.TryGetValue(content, out var saved) ? saved : null;
            try
            {
                Directory.CreateDirectory(Destination);
                var psi = NewProcessStartInfo(ytDlp);
                foreach (string argument in new[]
                         {
                             "--ignore-config", "--no-playlist", "--no-overwrites", "--no-colors",
                             "--socket-timeout", "30", "--retries", "3", "--fragment-retries", "3",
                             "--newline", "--progress", "--progress-delta", "0.3", "--no-simulate",
                             "--format", "bestvideo+bestaudio/best",
                             "--ffmpeg-location", Path.GetDirectoryName(ffmpeg)!,
                             "--paths", Destination,
                             "--output", "%(title).150B [%(id)s].%(ext)s",
                             "--progress-template", "download:MCGA_PROGRESS:%(progress)j",
                             "--progress-template", "postprocess:MCGA_PROCESSING",
                             "--print", "after_move:MCGA_FILE:%(filepath)j"
                         })
                {
                    psi.ArgumentList.Add(argument);
                }
                if (ValidBrowser(browser))
                {
                    psi.ArgumentList.Add("--cookies-from-browser");
                    psi.ArgumentList.Add(browser!);
                }
                psi.ArgumentList.Add("--");
                psi.ArgumentList.Add(VideoDownloadParser.ExtractUrl(content) ?? content);

                _process = new Process { StartInfo = psi, EnableRaisingEvents = true };
                _process.Start();
                _ = PumpOutputAsync(_process);
            }
            catch (Exception ex)
            {
                Error = ex.Message;
                Phase = DownloadPhase.Failed;
                _process?.Dispose();
                _process = null;
                StateChanged?.Invoke();
            }
        }

        private async Task PumpOutputAsync(Process process)
        {
            try
            {
                var stderrTask = PumpLinesAsync(process.StandardError);
                await PumpLinesAsync(process.StandardOutput);
                await stderrTask;
                await process.WaitForExitAsync();
                await Application.Current.Dispatcher.InvokeAsync(() =>
                {
                    if (Phase != DownloadPhase.Cancelled)
                    {
                        if (process.ExitCode == 0 && !string.IsNullOrEmpty(FilePath) && File.Exists(FilePath))
                        {
                            Phase = DownloadPhase.Completed;
                            Fraction = 1;
                        }
                        else
                        {
                            Error = string.IsNullOrWhiteSpace(_lastError)
                                ? $"下载失败 / Download failed (exit {process.ExitCode})"
                                : _lastError;
                            Phase = DownloadPhase.Failed;
                        }
                    }
                    _process?.Dispose();
                    _process = null;
                    StateChanged?.Invoke();
                });
            }
            catch (Exception ex)
            {
                await Application.Current.Dispatcher.InvokeAsync(() =>
                {
                    Error = ex.Message;
                    Phase = DownloadPhase.Failed;
                    _process?.Dispose();
                    _process = null;
                    StateChanged?.Invoke();
                });
            }
        }

        private async Task PumpLinesAsync(StreamReader reader)
        {
            while (true)
            {
                string? line = await reader.ReadLineAsync();
                if (line == null) break;
                string value = line.Trim();
                await Application.Current.Dispatcher.InvokeAsync(() => ConsumeLine(value));
            }
        }

        private void ConsumeLine(string line)
        {
            if (Phase == DownloadPhase.Cancelled) return;
            if (line.StartsWith("MCGA_PROGRESS:", StringComparison.Ordinal))
            {
                try
                {
                    using var document = JsonDocument.Parse(line[14..]);
                    var root = document.RootElement;
                    Phase = root.TryGetProperty("status", out var status) && status.GetString() == "finished"
                        ? DownloadPhase.Processing
                        : DownloadPhase.Downloading;
                    if (root.TryGetProperty("filename", out var filename) && filename.ValueKind == JsonValueKind.String)
                    {
                        Filename = Path.GetFileName(filename.GetString() ?? "");
                    }
                    double? total = null;
                    if (root.TryGetProperty("total_bytes", out var totalBytes) && totalBytes.TryGetDouble(out double totalValue))
                        total = totalValue;
                    else if (root.TryGetProperty("total_bytes_estimate", out var estimated) && estimated.TryGetDouble(out double estimatedValue))
                        total = estimatedValue;
                    if (total is > 0
                        && root.TryGetProperty("downloaded_bytes", out var downloaded)
                        && downloaded.TryGetDouble(out double downloadedValue))
                    {
                        Fraction = Math.Clamp(downloadedValue / total.Value, 0, 1);
                    }
                    Speed = root.TryGetProperty("speed", out var speed) && speed.TryGetDouble(out double speedValue)
                        ? speedValue
                        : null;
                    Eta = root.TryGetProperty("eta", out var eta) && eta.TryGetDouble(out double etaValue)
                        ? etaValue
                        : null;
                }
                catch
                {
                    // Ignore malformed progress output.
                }
            }
            else if (line.StartsWith("MCGA_PROCESSING", StringComparison.Ordinal))
            {
                Phase = DownloadPhase.Processing;
                Fraction = null;
                Speed = null;
                Eta = null;
            }
            else if (line.StartsWith("MCGA_FILE:", StringComparison.Ordinal))
            {
                try
                {
                    string? path = JsonSerializer.Deserialize<string>(line[10..]);
                    if (!string.IsNullOrEmpty(path)
                        && Path.GetFullPath(path).StartsWith(Path.GetFullPath(Destination), StringComparison.OrdinalIgnoreCase)
                        && File.Exists(path))
                    {
                        FilePath = path;
                        Filename = Path.GetFileName(path);
                    }
                }
                catch
                {
                    // Ignore malformed file output.
                }
            }
            else if (line.StartsWith("ERROR:", StringComparison.Ordinal))
            {
                _lastError = line.Length > 1500 ? line[..1500] : line;
            }
            StateChanged?.Invoke();
        }

        public void Cancel()
        {
            if (_process == null || !IsRunning) return;
            Phase = DownloadPhase.Cancelled;
            try
            {
                _process.Kill(true);
            }
            catch
            {
                // The process may have already exited.
            }
            StateChanged?.Invoke();
        }

        public void Clear()
        {
            if (!CanStart) return;
            Phase = null;
            Error = "";
            Fraction = null;
            Speed = null;
            Eta = null;
            FilePath = null;
            StateChanged?.Invoke();
        }

        public void OpenFile()
        {
            if (string.IsNullOrEmpty(FilePath) || !File.Exists(FilePath)) return;
            Process.Start(new ProcessStartInfo(FilePath) { UseShellExecute = true });
        }

        public void ShowInFolder()
        {
            if (string.IsNullOrEmpty(FilePath) || !File.Exists(FilePath)) return;
            Process.Start(new ProcessStartInfo("explorer.exe", $"/select,\"{FilePath}\"") { UseShellExecute = true });
        }

        private static VideoInfo? DecodeInfo(string json)
        {
            try
            {
                using var document = JsonDocument.Parse(json);
                JsonElement info = document.RootElement;
                if (info.TryGetProperty("entries", out var entries)
                    && entries.ValueKind == JsonValueKind.Array
                    && entries.GetArrayLength() > 0)
                {
                    info = entries[0];
                }

                var formats = new List<JsonElement>();
                if (info.TryGetProperty("formats", out var formatArray) && formatArray.ValueKind == JsonValueKind.Array)
                {
                    formats.AddRange(formatArray.EnumerateArray());
                }
                formats.Add(info);

                var videos = formats
                    .Where(format => IsVideo(format))
                    .OrderByDescending(FormatScore)
                    .ToList();
                if (videos.Count == 0) return null;
                var selected = videos[0];
                string? stream = selected.TryGetProperty("url", out var url) ? url.GetString() : null;
                string? thumbnail = info.TryGetProperty("thumbnail", out var thumb) ? thumb.GetString() : null;
                double? duration = info.TryGetProperty("duration", out var durationValue) && durationValue.TryGetDouble(out double seconds)
                    ? seconds
                    : null;
                var headers = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
                if (selected.TryGetProperty("http_headers", out var selectedHeaders)
                    && selectedHeaders.ValueKind == JsonValueKind.Object)
                {
                    foreach (var property in selectedHeaders.EnumerateObject())
                    {
                        if (property.Value.ValueKind == JsonValueKind.String)
                        {
                            headers[property.Name] = property.Value.GetString() ?? "";
                        }
                    }
                }
                return new VideoInfo
                {
                    Title = info.TryGetProperty("title", out var title) ? title.GetString() ?? "Video" : "Video",
                    Thumbnail = Uri.TryCreate(thumbnail, UriKind.Absolute, out var thumbUri) ? thumbUri.AbsoluteUri : null,
                    Stream = Uri.TryCreate(stream, UriKind.Absolute, out var streamUri) ? streamUri.AbsoluteUri : null,
                    Duration = duration,
                    Headers = headers
                };
            }
            catch
            {
                return null;
            }
        }

        private static bool IsVideo(JsonElement format)
        {
            string? codec = format.TryGetProperty("vcodec", out var vcodec) ? vcodec.GetString() : null;
            string extension = format.TryGetProperty("ext", out var ext) ? ext.GetString() ?? "" : "";
            bool codecMatches = codec != "none" && (codec != null || new[] { "mp4", "webm", "mov", "mkv" }.Contains(extension));
            string? url = format.TryGetProperty("url", out var urlValue) ? urlValue.GetString() : null;
            return codecMatches
                && Uri.TryCreate(url, UriKind.Absolute, out var uri)
                && uri.Scheme is "http" or "https";
        }

        private static double FormatScore(JsonElement format)
        {
            bool audio = format.TryGetProperty("acodec", out var acodec)
                && acodec.ValueKind == JsonValueKind.String
                && acodec.GetString() != "none";
            bool mp4 = format.TryGetProperty("ext", out var ext) && ext.GetString() == "mp4";
            double height = format.TryGetProperty("height", out var heightValue) && heightValue.TryGetDouble(out double value)
                ? value
                : 0;
            return (audio ? 1_000_000 : 0) + (mp4 ? 100_000 : 0) + height;
        }

        private static bool ValidBrowser(string? browser)
        {
            return browser is "chrome" or "edge" or "firefox";
        }

        private static ProcessStartInfo NewProcessStartInfo(string executable)
        {
            return new ProcessStartInfo
            {
                FileName = executable,
                UseShellExecute = false,
                RedirectStandardInput = true,
                RedirectStandardOutput = true,
                RedirectStandardError = true,
                CreateNoWindow = true
            };
        }

        private static string? FindTool(string name)
        {
            string executable = name + ".exe";
            string home = Environment.GetFolderPath(Environment.SpecialFolder.UserProfile);
            var folders = new[]
                {
                    Path.Combine(home, ".local", "bin"),
                    Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "Programs"),
                    Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles),
                    Environment.GetFolderPath(Environment.SpecialFolder.ProgramFilesX86)
                }
                .Concat((Environment.GetEnvironmentVariable("PATH") ?? "").Split(Path.PathSeparator))
                .Where(path => !string.IsNullOrWhiteSpace(path));
            foreach (string folder in folders)
            {
                try
                {
                    string path = Path.Combine(folder, executable);
                    if (File.Exists(path)) return path;
                }
                catch
                {
                    // Ignore malformed PATH entries.
                }
            }
            return null;
        }

        private bool SetProperty<T>(ref T storage, T value, [CallerMemberName] string? propertyName = null)
        {
            if (EqualityComparer<T>.Default.Equals(storage, value)) return false;
            storage = value;
            PropertyChanged?.Invoke(this, new PropertyChangedEventArgs(propertyName));
            return true;
        }
    }
}
