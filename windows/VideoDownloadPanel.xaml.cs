using System;
using System.Globalization;
using System.IO;
using System.Net.Http;
using System.Threading;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Media.Imaging;

namespace MCGA
{
    public partial class VideoDownloadPanel : UserControl
    {
        public static readonly DependencyProperty ContentTextProperty = DependencyProperty.Register(
            nameof(ContentText),
            typeof(string),
            typeof(VideoDownloadPanel),
            new PropertyMetadata("", OnContentChanged));

        private VideoDownloadManager? _manager;
        private VideoInfo? _info;
        private bool _loading;
        private bool _previewPlaying;
        private CancellationTokenSource? _thumbnailCancellation;

        public string ContentText
        {
            get => (string)GetValue(ContentTextProperty);
            set => SetValue(ContentTextProperty, value);
        }

        public VideoDownloadPanel()
        {
            InitializeComponent();
            BrowserBox.ItemsSource = new[] { "Default", "Chrome", "Edge", "Firefox" };
            BrowserBox.SelectedIndex = 0;
        }

        private static void OnContentChanged(DependencyObject sender, DependencyPropertyChangedEventArgs e)
        {
            if (sender is VideoDownloadPanel panel && panel.IsLoaded)
            {
                _ = panel.ResolveAsync();
            }
        }

        private void UserControl_Loaded(object sender, RoutedEventArgs e)
        {
            _manager = ((App)Application.Current).VideoDownloads;
            _manager.StateChanged += Manager_StateChanged;
            UpdateColors();
            ApplyLocalization();
            _ = ResolveAsync();
        }

        private void UserControl_Unloaded(object sender, RoutedEventArgs e)
        {
            if (_manager != null)
            {
                _manager.StateChanged -= Manager_StateChanged;
            }
            _thumbnailCancellation?.Cancel();
            StopPreview();
        }

        private void UpdateColors()
        {
            if (Window.GetWindow(this)?.DataContext is ClipboardPopoverWindow window)
            {
                StatusText.Foreground = window.TextSecondaryBrush;
                DurationText.Foreground = window.TextSecondaryBrush;
                ProgressText.Foreground = window.TextSecondaryBrush;
            }
        }

        private void ApplyLocalization()
        {
            var preferences = ((App)Application.Current).Preferences;
            LoadingText.Text = preferences.Language == AppLanguage.Zh ? "正在解析视频…" : "Resolving video…";
            PreviewButton.Content = preferences.Language == AppLanguage.Zh ? "预览视频" : "Preview video";
            DownloadButton.Content = preferences.Language == AppLanguage.Zh ? "下载视频（最高画质）" : "Download video (best quality)";
            RetryButton.Content = preferences.Language == AppLanguage.Zh ? "重新解析" : "Retry";
        }

        private async Task ResolveAsync()
        {
            if (_manager == null || _loading || string.IsNullOrWhiteSpace(ContentText)) return;
            _loading = true;
            LoadingText.Visibility = Visibility.Visible;
            TitleText.Text = "";
            StatusText.Text = "";
            PreviewButton.Visibility = Visibility.Collapsed;
            RetryButton.Visibility = Visibility.Collapsed;
            BrowserBox.Visibility = Visibility.Collapsed;
            DownloadButton.Visibility = Visibility.Collapsed;
            ThumbnailImage.Source = null;
            StopPreview();

            var resolution = await _manager.ResolveAsync(ContentText, SelectedBrowser(), retry: false);
            if (!IsLoaded) return;
            _loading = false;
            LoadingText.Visibility = Visibility.Collapsed;
            if (resolution.Info == null)
            {
                ShowUnavailable(resolution.Error);
                return;
            }

            _info = resolution.Info;
            TitleText.Text = _info.Title;
            PreviewButton.Visibility = _info.Stream == null ? Visibility.Collapsed : Visibility.Visible;
            DownloadButton.Visibility = Visibility.Visible;
            DownloadButton.IsEnabled = _manager.MissingTools.Count == 0;
            if (_info.Duration is double duration && duration >= 0 && duration < int.MaxValue)
            {
                DurationText.Text = ((App)Application.Current).Preferences.Language == AppLanguage.Zh
                    ? $"时长：{(int)duration} 秒"
                    : $"Duration: {(int)duration}s";
                DurationText.Visibility = Visibility.Visible;
            }
            else
            {
                DurationText.Visibility = Visibility.Collapsed;
            }
            if (_manager.MissingTools.Count > 0)
            {
                StatusText.Text = (((App)Application.Current).Preferences.Language == AppLanguage.Zh
                    ? "下载不可用：缺少 "
                    : "Download unavailable: missing ") + string.Join(", ", _manager.MissingTools);
            }
            _ = LoadThumbnailAsync(_info.Thumbnail);
            UpdateDownloadState();
        }

        private void ShowUnavailable(string error)
        {
            var preferences = ((App)Application.Current).Preferences;
            TitleText.Text = preferences.Language == AppLanguage.Zh ? "视频解析不可用" : "Video unavailable";
            StatusText.Text = error;
            StatusText.Visibility = Visibility.Visible;
            RetryButton.Visibility = Visibility.Visible;
            BrowserBox.Visibility = Visibility.Visible;
            DownloadButton.Visibility = Visibility.Collapsed;
        }

        private async Task LoadThumbnailAsync(string? url)
        {
            _thumbnailCancellation?.Cancel();
            if (string.IsNullOrWhiteSpace(url)) return;
            _thumbnailCancellation = new CancellationTokenSource();
            try
            {
                using var client = new HttpClient { Timeout = TimeSpan.FromSeconds(15) };
                byte[] bytes = await client.GetByteArrayAsync(url, _thumbnailCancellation.Token);
                using var stream = new MemoryStream(bytes);
                var bitmap = new BitmapImage();
                bitmap.BeginInit();
                bitmap.CacheOption = BitmapCacheOption.OnLoad;
                bitmap.StreamSource = stream;
                bitmap.EndInit();
                bitmap.Freeze();
                if (IsLoaded)
                {
                    ThumbnailImage.Source = bitmap;
                }
            }
            catch
            {
                // A missing thumbnail does not make the video unavailable.
            }
        }

        private void PreviewButton_Click(object sender, RoutedEventArgs e)
        {
            if (_info?.Stream == null) return;
            if (_previewPlaying)
            {
                StopPreview();
                return;
            }
            PreviewPlayer.Source = new Uri(_info.Stream);
            PreviewPlayer.Visibility = Visibility.Visible;
            ThumbnailImage.Visibility = Visibility.Collapsed;
            PreviewPlayer.Play();
            _previewPlaying = true;
            PreviewButton.Content = ((App)Application.Current).Preferences.Language == AppLanguage.Zh
                ? "关闭预览"
                : "Close preview";
        }

        private void StopPreview()
        {
            _previewPlaying = false;
            PreviewPlayer.Stop();
            PreviewPlayer.Source = null;
            PreviewPlayer.Visibility = Visibility.Collapsed;
            ThumbnailImage.Visibility = Visibility.Visible;
            if (IsLoaded)
            {
                PreviewButton.Content = ((App)Application.Current).Preferences.Language == AppLanguage.Zh
                    ? "预览视频"
                    : "Preview video";
            }
        }

        private void DownloadButton_Click(object sender, RoutedEventArgs e)
        {
            _manager?.Start(ContentText, SelectedBrowser());
        }

        private async void RetryButton_Click(object sender, RoutedEventArgs e)
        {
            if (_manager == null) return;
            await _manager.ResolveAsync(ContentText, SelectedBrowser(), retry: true);
            _loading = false;
            await ResolveAsync();
        }

        private string? SelectedBrowser()
        {
            return (BrowserBox.SelectedItem as string) switch
            {
                "Chrome" => "chrome",
                "Edge" => "edge",
                "Firefox" => "firefox",
                _ => null
            };
        }

        private void Manager_StateChanged()
        {
            Dispatcher.Invoke(UpdateDownloadState);
        }

        private void UpdateDownloadState()
        {
            if (_manager == null || _manager.Source != ContentText || _manager.Phase == null)
            {
                ProgressBar.Visibility = Visibility.Collapsed;
                ProgressText.Visibility = Visibility.Collapsed;
                return;
            }

            var phase = _manager.Phase.Value;
            ProgressBar.Visibility = phase is VideoDownloadManager.DownloadPhase.Preparing
                or VideoDownloadManager.DownloadPhase.Downloading
                or VideoDownloadManager.DownloadPhase.Processing
                ? Visibility.Visible
                : Visibility.Collapsed;
            ProgressText.Visibility = ProgressBar.Visibility;
            if (_manager.Fraction is double fraction)
            {
                ProgressBar.IsIndeterminate = false;
                ProgressBar.Value = fraction * 100;
            }
            else
            {
                ProgressBar.IsIndeterminate = phase != VideoDownloadManager.DownloadPhase.Completed;
            }

            var preferences = ((App)Application.Current).Preferences;
            bool zh = preferences.Language == AppLanguage.Zh;
            string title = phase switch
            {
                VideoDownloadManager.DownloadPhase.Preparing => zh ? "正在解析视频" : "Preparing video",
                VideoDownloadManager.DownloadPhase.Downloading => zh ? "正在下载" : "Downloading",
                VideoDownloadManager.DownloadPhase.Processing => zh ? "正在合并/处理" : "Merging / processing",
                VideoDownloadManager.DownloadPhase.Completed => zh ? "下载完成" : "Download complete",
                VideoDownloadManager.DownloadPhase.Failed => zh ? "下载失败" : "Download failed",
                _ => zh ? "已取消" : "Cancelled"
            };
            if (phase == VideoDownloadManager.DownloadPhase.Failed)
            {
                StatusText.Text = _manager.Error;
                StatusText.Visibility = Visibility.Visible;
            }
            else if (phase == VideoDownloadManager.DownloadPhase.Completed)
            {
                StatusText.Text = title;
                StatusText.Visibility = Visibility.Visible;
            }

            string detail = title;
            if (_manager.Fraction is double progress) detail += $" · {progress:P0}";
            if (_manager.Speed is double speed) detail += $" · {FormatBytes((long)speed)}/s";
            if (_manager.Eta is double eta) detail += zh ? $" · 剩余 {(int)eta} 秒" : $" · {(int)eta}s remaining";
            ProgressText.Text = detail;
        }

        private static string FormatBytes(long bytes)
        {
            string[] units = { "B", "KB", "MB", "GB" };
            double value = bytes;
            int unit = 0;
            while (value >= 1024 && unit < units.Length - 1)
            {
                value /= 1024;
                unit++;
            }
            return value.ToString("0.#", CultureInfo.CurrentCulture) + " " + units[unit];
        }
    }
}
