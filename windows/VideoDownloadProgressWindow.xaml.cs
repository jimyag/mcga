using System;
using System.Collections.Generic;
using System.ComponentModel;
using System.Globalization;
using System.Runtime.CompilerServices;
using System.Windows;
using System.Windows.Media;

namespace MCGA
{
    public partial class VideoDownloadProgressWindow : Window, INotifyPropertyChanged
    {
        private readonly VideoDownloadManager _manager;
        private readonly AppPreferences _preferences;

        private Brush _windowBackground = Brushes.White;
        private Brush _borderBrushColor = Brushes.LightGray;
        private Brush _textPrimaryBrush = Brushes.Black;
        private Brush _textSecondaryBrush = Brushes.DarkGray;
        private Brush _accentBrush = Brushes.Teal;
        private string _title = "";
        private string _progressText = "";
        private string _errorText = "";
        private double _progressValue;
        private bool _isIndeterminate;

        public Brush WindowBackground { get => _windowBackground; set => SetProperty(ref _windowBackground, value); }
        public Brush BorderBrushColor { get => _borderBrushColor; set => SetProperty(ref _borderBrushColor, value); }
        public Brush TextPrimaryBrush { get => _textPrimaryBrush; set => SetProperty(ref _textPrimaryBrush, value); }
        public Brush TextSecondaryBrush { get => _textSecondaryBrush; set => SetProperty(ref _textSecondaryBrush, value); }
        public Brush AccentBrush { get => _accentBrush; set => SetProperty(ref _accentBrush, value); }
        public string StatusTitle { get => _title; set => SetProperty(ref _title, value); }
        public string ProgressText { get => _progressText; set => SetProperty(ref _progressText, value); }
        public string ErrorText { get => _errorText; set => SetProperty(ref _errorText, value); }
        public double ProgressValue { get => _progressValue; set => SetProperty(ref _progressValue, value); }
        public bool IsIndeterminate { get => _isIndeterminate; set => SetProperty(ref _isIndeterminate, value); }

        public string Filename => _manager.Filename;
        public string CancelText => _preferences.Text(TextKey.Cancel);
        public string RetryText => _preferences.Language == AppLanguage.Zh ? "重试" : "Retry";
        public string OpenText => _preferences.Language == AppLanguage.Zh ? "打开" : "Open";
        public string ShowInFolderText => _preferences.Language == AppLanguage.Zh ? "在文件夹中显示" : "Show in folder";
        public Visibility ProgressVisibility => _manager.IsRunning ? Visibility.Visible : Visibility.Collapsed;
        public Visibility RunningVisibility => _manager.IsRunning ? Visibility.Visible : Visibility.Collapsed;
        public Visibility CompletedVisibility => _manager.Phase == VideoDownloadManager.DownloadPhase.Completed
            ? Visibility.Visible
            : Visibility.Collapsed;
        public Visibility RetryVisibility => _manager.Phase is VideoDownloadManager.DownloadPhase.Failed
            or VideoDownloadManager.DownloadPhase.Cancelled
            ? Visibility.Visible
            : Visibility.Collapsed;
        public Visibility ErrorVisibility => string.IsNullOrWhiteSpace(_manager.Error)
            ? Visibility.Collapsed
            : Visibility.Visible;
        public Visibility FilenameVisibility => string.IsNullOrWhiteSpace(_manager.Filename)
            ? Visibility.Collapsed
            : Visibility.Visible;
        public Visibility CloseVisibility => _manager.IsRunning ? Visibility.Collapsed : Visibility.Visible;

        public VideoDownloadProgressWindow(VideoDownloadManager manager, AppPreferences preferences)
        {
            _manager = manager;
            _preferences = preferences;
            DataContext = this;
            InitializeComponent();
            BrowserBox.ItemsSource = new[] { "Default", "Chrome", "Edge", "Firefox" };
            BrowserBox.SelectedIndex = 0;
            _manager.StateChanged += Manager_StateChanged;
            SizeChanged += (_, _) => ((App)Application.Current).RepositionOverlays();
            UpdateAll();
        }

        public void UpdateAll()
        {
            UpdateTheme();
            StatusTitle = _manager.Phase switch
            {
                VideoDownloadManager.DownloadPhase.Preparing => Text("正在解析视频", "Preparing video"),
                VideoDownloadManager.DownloadPhase.Downloading => Text("正在下载", "Downloading"),
                VideoDownloadManager.DownloadPhase.Processing => Text("正在合并/处理", "Merging / processing"),
                VideoDownloadManager.DownloadPhase.Completed => Text("下载完成", "Download complete"),
                VideoDownloadManager.DownloadPhase.Failed => Text("下载失败", "Download failed"),
                VideoDownloadManager.DownloadPhase.Cancelled => Text("已取消", "Cancelled"),
                _ => ""
            };
            ErrorText = _manager.Error;
            ProgressValue = (_manager.Fraction ?? 0) * 100;
            IsIndeterminate = _manager.IsRunning && _manager.Fraction == null;
            ProgressText = BuildProgressText();
            NotifyStateProperties();
        }

        private string BuildProgressText()
        {
            var parts = new List<string>();
            if (_manager.Fraction is double fraction) parts.Add(fraction.ToString("P0", CultureInfo.CurrentCulture));
            if (_manager.Speed is double speed) parts.Add(FormatBytes((long)speed) + "/s");
            if (_manager.Eta is double eta)
            {
                parts.Add(_preferences.Language == AppLanguage.Zh
                    ? $"剩余 {(int)eta} 秒"
                    : $"{(int)eta}s remaining");
            }
            return string.Join(" · ", parts);
        }

        private void UpdateTheme()
        {
            if (!AppThemeResolver.IsDark(_preferences.Theme))
            {
                WindowBackground = Brush("#F4F7F6");
                BorderBrushColor = Brush("#CBD8D6");
                TextPrimaryBrush = Brush("#142122");
                TextSecondaryBrush = Brush("#4C6163");
                AccentBrush = Brush("#1A7E8C");
            }
            else
            {
                WindowBackground = Brush("#101314");
                BorderBrushColor = Brush("#324246");
                TextPrimaryBrush = Brush("#F2F7F7");
                TextSecondaryBrush = Brush("#AFC2C4");
                AccentBrush = Brush("#63C3D0");
            }
        }

        private static SolidColorBrush Brush(string color)
        {
            var brush = new SolidColorBrush((Color)ColorConverter.ConvertFromString(color));
            brush.Freeze();
            return brush;
        }

        private string Text(string zh, string en)
        {
            return _preferences.Language == AppLanguage.Zh ? zh : en;
        }

        private void NotifyStateProperties()
        {
            OnPropertyChanged(nameof(Filename));
            OnPropertyChanged(nameof(CancelText));
            OnPropertyChanged(nameof(RetryText));
            OnPropertyChanged(nameof(OpenText));
            OnPropertyChanged(nameof(ShowInFolderText));
            OnPropertyChanged(nameof(ProgressVisibility));
            OnPropertyChanged(nameof(RunningVisibility));
            OnPropertyChanged(nameof(CompletedVisibility));
            OnPropertyChanged(nameof(RetryVisibility));
            OnPropertyChanged(nameof(ErrorVisibility));
            OnPropertyChanged(nameof(FilenameVisibility));
            OnPropertyChanged(nameof(CloseVisibility));
        }

        private void Manager_StateChanged()
        {
            Dispatcher.Invoke(UpdateAll);
        }

        private void CancelButton_Click(object sender, RoutedEventArgs e)
        {
            _manager.Cancel();
        }

        private void RetryButton_Click(object sender, RoutedEventArgs e)
        {
            string? browser = (BrowserBox.SelectedItem as string) switch
            {
                "Chrome" => "chrome",
                "Edge" => "edge",
                "Firefox" => "firefox",
                _ => null
            };
            _manager.Start(_manager.Source, browser);
        }

        private void OpenButton_Click(object sender, RoutedEventArgs e)
        {
            _manager.OpenFile();
        }

        private void ShowInFolderButton_Click(object sender, RoutedEventArgs e)
        {
            _manager.ShowInFolder();
        }

        private void CloseButton_Click(object sender, RoutedEventArgs e)
        {
            _manager.Clear();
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

        protected override void OnClosed(EventArgs e)
        {
            _manager.StateChanged -= Manager_StateChanged;
            base.OnClosed(e);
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
