using System;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Net.Http;
using System.Net.Http.Headers;
using System.Reflection;
using System.Security.Cryptography;
using System.Text.Json;
using System.Threading;
using System.Threading.Tasks;
using System.Windows;

namespace MCGA
{
    public sealed class WindowsUpdateService
    {
        public enum UpdateStatus
        {
            Idle,
            Checking,
            Available,
            UpToDate,
            Downloading,
            Failed
        }

        private static readonly HttpClient Client = new HttpClient
        {
            Timeout = TimeSpan.FromSeconds(45)
        };

        private string? _downloadUrl;
        private string? _checksumUrl;
        private string? _expectedChecksum;
        private string? _releasePageUrl;

        public UpdateStatus Status { get; private set; }
        public string? UpdateAvailableVersion { get; private set; }
        public string? Error { get; private set; }
        public double? DownloadProgress { get; private set; }
        public string? ReleasePageUrl => _releasePageUrl;
        public bool ChecksumAvailable => !string.IsNullOrEmpty(_checksumUrl);
        public bool CanInstall => ChecksumAvailable && !string.IsNullOrEmpty(_downloadUrl);
        public bool IsBusy => Status is UpdateStatus.Checking or UpdateStatus.Downloading;
        public string CurrentVersion { get; }

        public event Action? Changed;
        public event Action<string>? UpdateAvailableFound;

        public WindowsUpdateService()
        {
            CurrentVersion = ReadCurrentVersion();
            Client.DefaultRequestHeaders.UserAgent.Add(new ProductInfoHeaderValue("MCGA-Windows", CurrentVersion));
            Client.DefaultRequestHeaders.Accept.Add(new MediaTypeWithQualityHeaderValue("application/vnd.github+json"));
        }

        public async Task CheckIfDueAsync(AppPreferences preferences)
        {
            if (!preferences.AutomaticallyCheckForUpdates) return;
            if (preferences.LastUpdateCheckUtc is DateTime last && DateTime.UtcNow - last < TimeSpan.FromDays(1)) return;
            await CheckAsync(preferences, manual: false);
        }

        public async Task CheckAsync(AppPreferences preferences, bool manual)
        {
            if (IsBusy) return;
            Status = UpdateStatus.Checking;
            Error = null;
            UpdateAvailableVersion = null;
            DownloadProgress = null;
            _downloadUrl = null;
            _checksumUrl = null;
            _expectedChecksum = null;
            _releasePageUrl = null;
            Notify();

            try
            {
                string apiUrl = Environment.GetEnvironmentVariable("MCGA_UPDATE_API_URL")
                    ?? "https://api.github.com/repos/jimyag/mcga/releases/latest";
                using var response = await Client.GetAsync(apiUrl);
                response.EnsureSuccessStatusCode();
                await using var stream = await response.Content.ReadAsStreamAsync();
                using var document = await JsonDocument.ParseAsync(stream);
                var root = document.RootElement;
                string tag = root.TryGetProperty("tag_name", out var tagValue)
                    ? tagValue.GetString() ?? ""
                    : "";
                _releasePageUrl = root.TryGetProperty("html_url", out var pageValue)
                    ? pageValue.GetString()
                    : null;
                Version? latest = ParseVersion(tag);
                if (latest == null)
                {
                    throw new InvalidOperationException($"Unrecognized release version: {tag}");
                }
                Version current = ParseVersion(CurrentVersion) ?? new Version(0, 0, 0);
                if (latest <= current)
                {
                    Status = UpdateStatus.UpToDate;
                    return;
                }

                UpdateAvailableVersion = tag.TrimStart('v', 'V');
                if (root.TryGetProperty("assets", out var assets) && assets.ValueKind == JsonValueKind.Array)
                {
                    foreach (var asset in assets.EnumerateArray())
                    {
                        string name = asset.TryGetProperty("name", out var nameValue) ? nameValue.GetString() ?? "" : "";
                        string url = asset.TryGetProperty("browser_download_url", out var urlValue) ? urlValue.GetString() ?? "" : "";
                        if (name.Equals("MCGA.exe", StringComparison.OrdinalIgnoreCase)) _downloadUrl = url;
                        else if (name.Equals("MCGA.exe.sha256", StringComparison.OrdinalIgnoreCase)) _checksumUrl = url;
                    }
                }
                Status = UpdateStatus.Available;
                UpdateAvailableFound?.Invoke(UpdateAvailableVersion);
            }
            catch (Exception ex)
            {
                Error = ex.Message;
                Status = UpdateStatus.Failed;
                AppLogger.Error("Update check failed", ex);
            }
            finally
            {
                preferences.LastUpdateCheckUtc = DateTime.UtcNow;
                preferences.Save();
                Notify();
            }
        }

        public async Task DownloadAndInstallAsync(AppPreferences preferences)
        {
            if (IsBusy || !CanInstall || string.IsNullOrEmpty(UpdateAvailableVersion)) return;
            Status = UpdateStatus.Downloading;
            Error = null;
            DownloadProgress = 0;
            Notify();

            string? downloadedFile = null;
            string? partialFile = null;
            try
            {
                if (string.IsNullOrEmpty(_checksumUrl))
                {
                    throw new InvalidOperationException("The release has no checksum asset.");
                }
                string checksumText = await Client.GetStringAsync(_checksumUrl);
                _expectedChecksum = checksumText
                    .Split((char[]?)null, StringSplitOptions.RemoveEmptyEntries)
                    .FirstOrDefault();
                if (_expectedChecksum == null
                    || _expectedChecksum.Length != 64
                    || !_expectedChecksum.All(Uri.IsHexDigit))
                {
                    throw new InvalidDataException("The release checksum is invalid.");
                }

                string directory = Path.Combine(
                    Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
                    "MCGA",
                    "updates");
                Directory.CreateDirectory(directory);
                downloadedFile = Path.Combine(directory, $"MCGA-{UpdateAvailableVersion}.exe");
                partialFile = downloadedFile + ".download";
                using (var response = await Client.GetAsync(_downloadUrl, HttpCompletionOption.ResponseHeadersRead))
                {
                    response.EnsureSuccessStatusCode();
                    long? total = response.Content.Headers.ContentLength;
                    await using var input = await response.Content.ReadAsStreamAsync();
                    await using var output = new FileStream(partialFile, FileMode.Create, FileAccess.Write, FileShare.None, 81920, true);
                    var buffer = new byte[81920];
                    long received = 0;
                    while (true)
                    {
                        int count = await input.ReadAsync(buffer);
                        if (count == 0) break;
                        await output.WriteAsync(buffer.AsMemory(0, count));
                        received += count;
                        if (total is > 0)
                        {
                            DownloadProgress = Math.Clamp((double)received / total.Value, 0, 1);
                            Notify();
                        }
                    }
                }
                if (File.Exists(downloadedFile)) File.Delete(downloadedFile);
                File.Move(partialFile, downloadedFile);

                string actualChecksum;
                await using (var file = File.OpenRead(downloadedFile))
                {
                    actualChecksum = Convert.ToHexString(await SHA256.HashDataAsync(file));
                }
                if (!actualChecksum.Equals(_expectedChecksum, StringComparison.OrdinalIgnoreCase))
                {
                    throw new InvalidDataException("The downloaded update failed SHA-256 verification.");
                }

                AppLogger.Info($"Update {UpdateAvailableVersion} downloaded and verified.");
                ApplyUpdate(downloadedFile);
                AppLogger.Info("Update installed; starting the new executable.");
                preferences.LastUpdateCheckUtc = DateTime.UtcNow;
                preferences.Save();
                Application.Current.Shutdown();
            }
            catch (Exception ex)
            {
                Error = ex.Message;
                Status = UpdateStatus.Failed;
                if (downloadedFile != null)
                {
                    try
                    {
                        if (File.Exists(downloadedFile)) File.Delete(downloadedFile);
                    }
                    catch
                    {
                        // Leave the verified file for manual recovery.
                    }
                }
                if (partialFile != null)
                {
                    try
                    {
                        if (File.Exists(partialFile)) File.Delete(partialFile);
                    }
                    catch
                    {
                        // Best-effort cleanup only.
                    }
                }
                AppLogger.Error("Update installation failed", ex);
                Notify();
            }
        }

        public void OpenReleasePage()
        {
            if (string.IsNullOrEmpty(_releasePageUrl)) return;
            Process.Start(new ProcessStartInfo(_releasePageUrl) { UseShellExecute = true });
        }

        public static void CleanupOldBinary()
        {
            try
            {
                string? executable = Environment.ProcessPath;
                if (string.IsNullOrEmpty(executable)) return;
                string old = executable + ".old";
                if (File.Exists(old)) File.Delete(old);
            }
            catch
            {
                // The previous process may still be exiting; the next launch retries.
            }
        }

        private static void ApplyUpdate(string downloadedFile)
        {
            string executable = Environment.ProcessPath
                ?? Path.Combine(AppContext.BaseDirectory, "MCGA.exe");
            if (!executable.EndsWith(".exe", StringComparison.OrdinalIgnoreCase))
            {
                throw new InvalidOperationException("The running app is not a Windows executable.");
            }

            string backup = executable + ".old";
            try
            {
                if (File.Exists(backup)) File.Delete(backup);
            }
            catch
            {
                // A previous process may still be releasing the old image.
            }

            File.Move(executable, backup);
            try
            {
                File.Move(downloadedFile, executable);
                Process.Start(new ProcessStartInfo(executable)
                {
                    UseShellExecute = true,
                    WorkingDirectory = Path.GetDirectoryName(executable)
                });
            }
            catch
            {
                try
                {
                    if (File.Exists(executable)) File.Delete(executable);
                    File.Move(backup, executable);
                }
                catch
                {
                    // The backup remains next to the executable for manual recovery.
                }
                throw;
            }
        }

        private static string ReadCurrentVersion()
        {
            var assembly = typeof(WindowsUpdateService).Assembly;
            string? informational = assembly.GetCustomAttribute<AssemblyInformationalVersionAttribute>()?.InformationalVersion;
            if (!string.IsNullOrWhiteSpace(informational))
            {
                string value = informational.Split('+')[0];
                if (Version.TryParse(value, out var parsed)) return parsed.ToString(3);
            }
            return assembly.GetName().Version?.ToString(3) ?? "0.0.0";
        }

        private static Version? ParseVersion(string value)
        {
            string text = value.Trim().TrimStart('v', 'V').Split('-', '+')[0];
            return Version.TryParse(text, out var version) ? version : null;
        }

        private void Notify()
        {
            Changed?.Invoke();
        }
    }
}
