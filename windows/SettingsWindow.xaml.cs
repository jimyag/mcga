using System;
using System.Collections.Generic;
using System.ComponentModel;
using System.Linq;
using System.Runtime.CompilerServices;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Media;
using MCGA.MCGACore;
using Brush = System.Windows.Media.Brush;

namespace MCGA
{
    public partial class SettingsWindow : Window, INotifyPropertyChanged
    {
        public ClipboardModel Model { get; }
        public AppPreferences Preferences { get; }
        private readonly WindowsUpdateService _updates;

        private bool _allowClose;
        private bool _updatingControls;
        private bool _recordingShortcut;
        private bool _showingParsers;
        private string _updateStatusText = "";
        private string _updateButtonText = "";
        private double _updateProgressValue;
        private Visibility _updateProgressVisibility = Visibility.Collapsed;
        private bool _isUpdateIndeterminate;

        private Brush _windowBackground = Brushes.White;
        private Brush _headerBackground = Brushes.White;
        private Brush _cardBackground = Brushes.White;
        private Brush _borderBrushColor = Brushes.LightGray;
        private Brush _textPrimaryBrush = Brushes.Black;
        private Brush _textSecondaryBrush = Brushes.DarkGray;
        private Brush _accentBrush = Brushes.Teal;
        private Brush _hoverBackground = Brushes.WhiteSmoke;
        private Brush _toggleOffBackground = Brushes.LightGray;
        private Brush _embossedBackground = Brushes.WhiteSmoke;

        public Brush WindowBackground { get => _windowBackground; set => SetProperty(ref _windowBackground, value); }
        public Brush HeaderBackground { get => _headerBackground; set => SetProperty(ref _headerBackground, value); }
        public Brush CardBackground { get => _cardBackground; set => SetProperty(ref _cardBackground, value); }
        public Brush BorderBrushColor { get => _borderBrushColor; set => SetProperty(ref _borderBrushColor, value); }
        public Brush TextPrimaryBrush { get => _textPrimaryBrush; set => SetProperty(ref _textPrimaryBrush, value); }
        public Brush TextSecondaryBrush { get => _textSecondaryBrush; set => SetProperty(ref _textSecondaryBrush, value); }
        public Brush AccentBrush { get => _accentBrush; set => SetProperty(ref _accentBrush, value); }
        public Brush HoverBackground { get => _hoverBackground; set => SetProperty(ref _hoverBackground, value); }
        public Brush ToggleOffBackground { get => _toggleOffBackground; set => SetProperty(ref _toggleOffBackground, value); }
        public Brush EmbossedBackground { get => _embossedBackground; set => SetProperty(ref _embossedBackground, value); }

        public bool IsStartupEnabled
        {
            get => StartupManager.IsEnabled();
            set
            {
                StartupManager.SetEnabled(value);
                OnPropertyChanged();
            }
        }

        public bool IsOverlayEnabled
        {
            get => Preferences.OverlayEnabled;
            set
            {
                if (Preferences.OverlayEnabled == value) return;
                Preferences.OverlayEnabled = value;
                Preferences.Save();
                OnPropertyChanged();
            }
        }

        public bool IsHistoryShortcutEnabled
        {
            get => Preferences.HistoryShortcutEnabled;
            set
            {
                if (Preferences.HistoryShortcutEnabled == value) return;
                Preferences.HistoryShortcutEnabled = value;
                Preferences.Save();
                OnPropertyChanged();
                ((App)Application.Current).NotifyPreferenceChanged();
            }
        }

        public bool IsAutoUpdateEnabled
        {
            get => Preferences.AutomaticallyCheckForUpdates;
            set
            {
                if (Preferences.AutomaticallyCheckForUpdates == value) return;
                Preferences.AutomaticallyCheckForUpdates = value;
                Preferences.Save();
                OnPropertyChanged();
            }
        }

        public string UpdateStatusText { get => _updateStatusText; private set => SetProperty(ref _updateStatusText, value); }
        public string UpdateButtonText { get => _updateButtonText; private set => SetProperty(ref _updateButtonText, value); }
        public double UpdateProgressValue { get => _updateProgressValue; private set => SetProperty(ref _updateProgressValue, value); }
        public Visibility UpdateProgressVisibility { get => _updateProgressVisibility; private set => SetProperty(ref _updateProgressVisibility, value); }
        public bool IsUpdateIndeterminate { get => _isUpdateIndeterminate; private set => SetProperty(ref _isUpdateIndeterminate, value); }
        public bool IsUpdateButtonEnabled => !_updates.IsBusy
            && (_updates.Status != WindowsUpdateService.UpdateStatus.Available
                || _updates.CanInstall
                || !string.IsNullOrEmpty(_updates.ReleasePageUrl));

        public SettingsWindow(ClipboardModel model, AppPreferences preferences)
        {
            Model = model;
            Preferences = preferences;
            _updates = ((App)Application.Current).Updates;
            DataContext = this;

            InitializeComponent();
            _updates.Changed += Updates_Changed;
            UpdateThemeAndLanguage();
            ShowGeneral();
        }

        public void UpdateThemeAndLanguage()
        {
            GeneralTabText.Text = Preferences.Text(TextKey.General);
            ParsersTabText.Text = Preferences.Text(TextKey.Parsers);
            GeneralSectionText.Text = Preferences.Text(TextKey.General);
            LanguageLabel.Text = Preferences.Text(TextKey.Language);
            ThemeLabel.Text = Preferences.Text(TextKey.Theme);
            StartAtLoginLabel.Text = Preferences.Text(TextKey.StartAtLogin);
            HistoryRetentionLabel.Text = Preferences.Text(TextKey.HistoryRetention);
            OverlaySectionText.Text = Preferences.Text(TextKey.Overlay);
            ShowOverlayLabel.Text = Preferences.Text(TextKey.ShowOverlay);
            OverlayDurationLabel.Text = Preferences.Text(TextKey.OverlayDuration);
            ShortcutSectionText.Text = Preferences.Text(TextKey.Shortcut);
            EnableShortcutLabel.Text = Preferences.Text(TextKey.EnableHistoryShortcut);
            HistoryShortcutLabel.Text = Preferences.Text(TextKey.HistoryShortcut);
            UpdatesSectionText.Text = Preferences.Text(TextKey.Updates);
            AutoUpdateLabel.Text = Preferences.Text(TextKey.AutomaticallyCheckForUpdates);
            CurrentVersionLabel.Text = Preferences.Format(TextKey.CurrentVersion, _updates.CurrentVersion);
            CurrentVersionValue.Text = _updates.CurrentVersion;
            ParserSearchPlaceholder.Text = Preferences.Text(TextKey.SearchParsers);
            NoMatchingParsersText.Text = Preferences.Text(TextKey.NoMatchingParsers);

            PopulateControls();
            BuildParserGroups();
            UpdateTheme();
            UpdateShortcutButton();
            UpdateTabAppearance();
            OnPropertyChanged(nameof(IsStartupEnabled));
            OnPropertyChanged(nameof(IsOverlayEnabled));
            OnPropertyChanged(nameof(IsHistoryShortcutEnabled));
            OnPropertyChanged(nameof(IsAutoUpdateEnabled));
            RefreshUpdateUi();
        }

        private void PopulateControls()
        {
            _updatingControls = true;
            LanguageBox.ItemsSource = new[] { Preferences.Text(TextKey.Chinese), Preferences.Text(TextKey.English) };
            LanguageBox.SelectedIndex = Preferences.Language == AppLanguage.Zh ? 0 : 1;

            ThemeBox.ItemsSource = new[]
            {
                Preferences.Text(TextKey.SystemWord),
                Preferences.Text(TextKey.LightWord),
                Preferences.Text(TextKey.DarkWord)
            };
            ThemeBox.SelectedIndex = Preferences.Theme switch
            {
                AppTheme.System => 0,
                AppTheme.Light => 1,
                _ => 2
            };

            var retentionOptions = new List<NumberOption>
            {
                new NumberOption(0, Preferences.Text(TextKey.Unlimited)),
                new NumberOption(7, Preferences.Format(TextKey.RetentionDaysValue, 7)),
                new NumberOption(30, Preferences.Format(TextKey.RetentionDaysValue, 30)),
                new NumberOption(90, Preferences.Format(TextKey.RetentionDaysValue, 90)),
                new NumberOption(180, Preferences.Format(TextKey.RetentionDaysValue, 180)),
                new NumberOption(365, Preferences.Format(TextKey.RetentionDaysValue, 365))
            };
            RetentionBox.ItemsSource = retentionOptions;
            RetentionBox.SelectedIndex = Math.Max(0, retentionOptions.FindIndex(option => option.Value == Preferences.HistoryRetentionDays));

            var overlayOptions = new[] { 3, 5, 8, 10, 15, 30 }
                .Select(value => new NumberOption(value, Preferences.Format(TextKey.SecondsValue, value)))
                .ToList();
            OverlayDurationBox.ItemsSource = overlayOptions;
            OverlayDurationBox.SelectedIndex = Math.Max(0, overlayOptions.FindIndex(option => option.Value == Preferences.OverlaySeconds));
            _updatingControls = false;
        }

        private void UpdateTheme()
        {
            if (!AppThemeResolver.IsDark(Preferences.Theme))
            {
                WindowBackground = Brush("#F3F5F4");
                HeaderBackground = Brush("#F7F9F8");
                CardBackground = Brush("#F8FAF9");
                BorderBrushColor = Brush("#CDD8D6");
                TextPrimaryBrush = Brush("#142122");
                TextSecondaryBrush = Brush("#4C6163");
                AccentBrush = Brush("#1A7E8C");
                HoverBackground = Brush("#E5ECEB");
                ToggleOffBackground = Brush("#C9D2D1");
                EmbossedBackground = Brush("#EAF0EF");
            }
            else
            {
                WindowBackground = Brush("#101314");
                HeaderBackground = Brush("#172022");
                CardBackground = Brush("#1A2124");
                BorderBrushColor = Brush("#324246");
                TextPrimaryBrush = Brush("#F2F7F7");
                TextSecondaryBrush = Brush("#AFC2C4");
                AccentBrush = Brush("#3FA7B6");
                HoverBackground = Brush("#243236");
                ToggleOffBackground = Brush("#49595D");
                EmbossedBackground = Brush("#20292C");
            }
        }

        private static SolidColorBrush Brush(string color)
        {
            var brush = new SolidColorBrush((Color)ColorConverter.ConvertFromString(color));
            brush.Freeze();
            return brush;
        }

        private void BuildParserGroups()
        {
            string query = ParserSearchBox?.Text?.Trim() ?? "";
            var infos = Model.ParserInfos.Where(info => Matches(info, query)).ToList();
            var groups = new List<ParserGroupViewModel>();
            foreach (var category in Enum.GetValues<ParserCategory>())
            {
                var parsers = infos
                    .Where(info => info.Category == category)
                    .Select(info => new ParserViewModel(info, Preferences))
                    .ToList();
                if (parsers.Count == 0) continue;
                groups.Add(new ParserGroupViewModel(CategoryLabel(category), parsers));
            }

            ParserGroupsList.ItemsSource = groups;
            int enabled = Model.ParserInfos.Count(info => Preferences.IsParserEnabled(info.Name));
            EnabledParsersCountText.Text = Preferences.Format(TextKey.EnabledParsersCount, enabled, Model.ParserInfos.Count);
            NoMatchingParsersText.Visibility = groups.Count == 0 ? Visibility.Visible : Visibility.Collapsed;
            ParserSearchPlaceholder.Visibility = string.IsNullOrEmpty(ParserSearchBox?.Text)
                ? Visibility.Visible
                : Visibility.Collapsed;
        }

        private static bool Matches(ParserInfo info, string query)
        {
            if (query.Length == 0) return true;
            var fields = new List<string> { info.Name, info.ZhDescription, info.EnDescription };
            foreach (var example in info.Examples)
            {
                fields.Add(example.Input);
                fields.Add(example.ZhExpected);
                fields.Add(example.EnExpected);
            }
            return fields.Any(value => value.IndexOf(query, StringComparison.CurrentCultureIgnoreCase) >= 0);
        }

        private string CategoryLabel(ParserCategory category)
        {
            return category switch
            {
                ParserCategory.Custom => Preferences.Text(TextKey.CategoryCustom),
                ParserCategory.Generator => Preferences.Text(TextKey.CategoryGenerator),
                ParserCategory.Identifier => Preferences.Text(TextKey.CategoryIdentifier),
                ParserCategory.Network => Preferences.Text(TextKey.CategoryNetwork),
                ParserCategory.Time => Preferences.Text(TextKey.CategoryTime),
                ParserCategory.DataFormat => Preferences.Text(TextKey.CategoryDataFormat),
                _ => Preferences.Text(TextKey.CategoryText)
            };
        }

        private void LanguageBox_SelectionChanged(object sender, SelectionChangedEventArgs e)
        {
            if (_updatingControls || LanguageBox.SelectedIndex < 0) return;
            var language = LanguageBox.SelectedIndex == 0 ? AppLanguage.Zh : AppLanguage.En;
            if (Preferences.Language == language) return;
            Preferences.Language = language;
            Preferences.Save();
            ((App)Application.Current).NotifyPreferenceChanged();
        }

        private void ThemeBox_SelectionChanged(object sender, SelectionChangedEventArgs e)
        {
            if (_updatingControls || ThemeBox.SelectedIndex < 0) return;
            var theme = ThemeBox.SelectedIndex switch
            {
                0 => AppTheme.System,
                1 => AppTheme.Light,
                _ => AppTheme.Dark
            };
            if (Preferences.Theme == theme) return;
            Preferences.Theme = theme;
            Preferences.Save();
            ((App)Application.Current).NotifyPreferenceChanged();
        }

        private void RetentionBox_SelectionChanged(object sender, SelectionChangedEventArgs e)
        {
            if (_updatingControls || RetentionBox.SelectedItem is not NumberOption option) return;
            if (Preferences.HistoryRetentionDays == option.Value) return;
            Preferences.HistoryRetentionDays = option.Value;
            Preferences.Save();
            ((App)Application.Current).NotifyPreferenceChanged();
        }

        private void OverlayDurationBox_SelectionChanged(object sender, SelectionChangedEventArgs e)
        {
            if (_updatingControls || OverlayDurationBox.SelectedItem is not NumberOption option) return;
            if (Preferences.OverlaySeconds == option.Value) return;
            Preferences.OverlaySeconds = option.Value;
            Preferences.Save();
        }

        private void ParserSearchBox_TextChanged(object sender, TextChangedEventArgs e)
        {
            BuildParserGroups();
        }

        private void GeneralTabButton_Click(object sender, RoutedEventArgs e)
        {
            ShowGeneral();
        }

        private void ParsersTabButton_Click(object sender, RoutedEventArgs e)
        {
            Model.ReloadParsersIfConfigChanged();
            BuildParserGroups();
            _showingParsers = true;
            GeneralScroll.Visibility = Visibility.Collapsed;
            ParsersPanel.Visibility = Visibility.Visible;
            UpdateTabAppearance();
        }

        private void ShowGeneral()
        {
            _showingParsers = false;
            GeneralScroll.Visibility = Visibility.Visible;
            ParsersPanel.Visibility = Visibility.Collapsed;
            UpdateTabAppearance();
        }

        private void UpdateTabAppearance()
        {
            if (GeneralTabButton?.Parent is null) return;
            GeneralTabButton.Background = _showingParsers ? Brushes.Transparent : HoverBackground;
            ParsersTabButton.Background = _showingParsers ? HoverBackground : Brushes.Transparent;
            GeneralTabButton.Foreground = _showingParsers ? TextSecondaryBrush : AccentBrush;
            ParsersTabButton.Foreground = _showingParsers ? AccentBrush : TextSecondaryBrush;
            (GeneralTabButton.Content as StackPanel)?.Children.OfType<TextBlock>().Last().SetValue(
                TextBlock.ForegroundProperty,
                GeneralTabButton.Foreground);
            (ParsersTabButton.Content as StackPanel)?.Children.OfType<TextBlock>().Last().SetValue(
                TextBlock.ForegroundProperty,
                ParsersTabButton.Foreground);
        }

        private void ShortcutButton_Click(object sender, RoutedEventArgs e)
        {
            _recordingShortcut = true;
            ShortcutButton.Content = Preferences.Text(TextKey.ClickToRecordShortcut);
            ShortcutButton.Focus();
        }

        private async void UpdateButton_Click(object sender, RoutedEventArgs e)
        {
            if (_updates.IsBusy) return;
            if (_updates.Status == WindowsUpdateService.UpdateStatus.Available)
            {
                if (_updates.CanInstall)
                {
                    await _updates.DownloadAndInstallAsync(Preferences);
                }
                else
                {
                    _updates.OpenReleasePage();
                }
                return;
            }
            await _updates.CheckAsync(Preferences, manual: true);
        }

        private void Updates_Changed()
        {
            Dispatcher.Invoke(RefreshUpdateUi);
        }

        private void RefreshUpdateUi()
        {
            UpdateStatusText = _updates.Status switch
            {
                WindowsUpdateService.UpdateStatus.Checking => Preferences.Text(TextKey.CheckingForUpdates),
                WindowsUpdateService.UpdateStatus.Downloading => Preferences.Text(TextKey.DownloadingUpdate),
                WindowsUpdateService.UpdateStatus.Available when !_updates.ChecksumAvailable
                    => Preferences.Text(TextKey.UpdateChecksumMissing),
                WindowsUpdateService.UpdateStatus.Available
                    => Preferences.Format(TextKey.UpdateAvailable, _updates.UpdateAvailableVersion ?? ""),
                WindowsUpdateService.UpdateStatus.UpToDate => Preferences.Text(TextKey.UpToDate),
                WindowsUpdateService.UpdateStatus.Failed
                    => Preferences.Format(TextKey.UpdateFailed, _updates.Error ?? ""),
                _ => ""
            };
            UpdateButtonText = _updates.Status == WindowsUpdateService.UpdateStatus.Available
                ? (_updates.CanInstall
                    ? Preferences.Format(TextKey.UpdateAvailable, _updates.UpdateAvailableVersion ?? "")
                    : Preferences.Text(TextKey.OpenReleasePage))
                : Preferences.Text(TextKey.CheckForUpdates);
            UpdateProgressVisibility = _updates.Status == WindowsUpdateService.UpdateStatus.Downloading
                ? Visibility.Visible
                : Visibility.Collapsed;
            UpdateProgressValue = (_updates.DownloadProgress ?? 0) * 100;
            IsUpdateIndeterminate = _updates.Status == WindowsUpdateService.UpdateStatus.Downloading
                && _updates.DownloadProgress == null;
            OnPropertyChanged(nameof(IsUpdateButtonEnabled));
        }

        private void Window_PreviewKeyDown(object sender, KeyEventArgs e)
        {
            if (!_recordingShortcut) return;
            e.Handled = true;
            if (e.Key == Key.Escape)
            {
                _recordingShortcut = false;
                UpdateShortcutButton();
                return;
            }

            Key key = e.Key == Key.System ? e.SystemKey : e.Key;
            if (key is Key.LeftCtrl or Key.RightCtrl or Key.LeftAlt or Key.RightAlt
                or Key.LeftShift or Key.RightShift or Key.LWin or Key.RWin)
            {
                return;
            }

            var modifiers = new List<string>();
            if ((Keyboard.Modifiers & ModifierKeys.Control) != 0) modifiers.Add("Ctrl");
            if ((Keyboard.Modifiers & ModifierKeys.Alt) != 0) modifiers.Add("Alt");
            if ((Keyboard.Modifiers & ModifierKeys.Shift) != 0) modifiers.Add("Shift");
            if ((Keyboard.Modifiers & ModifierKeys.Windows) != 0) modifiers.Add("Win");
            if (modifiers.Count == 0)
            {
                ShortcutButton.Content = Preferences.Text(TextKey.ClickToRecordShortcut);
                return;
            }

            Preferences.HistoryShortcut = string.Join("+", modifiers.Append(KeyLabel(key)));
            Preferences.HistoryShortcutEnabled = true;
            Preferences.Save();
            _recordingShortcut = false;
            IsHistoryShortcutEnabledPropertyChanged();
            UpdateShortcutButton();
            ((App)Application.Current).NotifyPreferenceChanged();
        }

        private void IsHistoryShortcutEnabledPropertyChanged()
        {
            OnPropertyChanged(nameof(IsHistoryShortcutEnabled));
        }

        private static string KeyLabel(Key key)
        {
            if (key >= Key.A && key <= Key.Z) return key.ToString();
            if (key >= Key.D0 && key <= Key.D9) return key.ToString().Substring(1);
            return key switch
            {
                Key.Oem3 => "`",
                Key.OemMinus => "-",
                Key.OemPlus => "=",
                Key.OemOpenBrackets => "[",
                Key.Oem6 => "]",
                Key.Oem5 => "\\",
                Key.Oem1 => ";",
                Key.OemQuotes => "'",
                Key.OemComma => ",",
                Key.OemPeriod => ".",
                Key.OemQuestion => "/",
                _ => key.ToString()
            };
        }

        private void UpdateShortcutButton()
        {
            ShortcutButton.Content = Preferences.HistoryShortcut;
            ShortcutButton.IsEnabled = Preferences.HistoryShortcutEnabled;
        }

        public void CloseForExit()
        {
            _allowClose = true;
            Close();
        }

        protected override void OnClosed(EventArgs e)
        {
            _updates.Changed -= Updates_Changed;
            base.OnClosed(e);
        }

        private void Window_Closing(object? sender, CancelEventArgs e)
        {
            if (_allowClose) return;
            e.Cancel = true;
            Hide();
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

    public sealed class NumberOption
    {
        public int Value { get; }
        public string Label { get; }

        public NumberOption(int value, string label)
        {
            Value = value;
            Label = label;
        }

        public override string ToString() => Label;
    }

    public sealed class ParserGroupViewModel
    {
        public string Title { get; }
        public List<ParserViewModel> Parsers { get; }

        public ParserGroupViewModel(string title, List<ParserViewModel> parsers)
        {
            Title = title;
            Parsers = parsers;
        }
    }

    public class ParserViewModel : INotifyPropertyChanged
    {
        private readonly ParserInfo _info;
        private readonly AppPreferences _preferences;

        public string Name => _info.Name;
        public string Description => _preferences.Language == AppLanguage.Zh ? _info.ZhDescription : _info.EnDescription;
        public List<ParserExampleViewModel> Examples { get; }
        public Visibility ExamplesVisibility => Examples.Count > 0 ? Visibility.Visible : Visibility.Collapsed;
        public string OverlayText => _preferences.Text(IsOverlayEnabled ? TextKey.ShowsOverlay : TextKey.HistoryOnly);

        public bool IsEnabled
        {
            get => _preferences.IsParserEnabled(Name);
            set
            {
                _preferences.SetParserEnabled(Name, value);
                OnPropertyChanged();
            }
        }

        public bool IsOverlayEnabled
        {
            get => _preferences.IsParserOverlayEnabled(Name);
            set
            {
                _preferences.SetParserOverlayEnabled(Name, value);
                OnPropertyChanged();
                OnPropertyChanged(nameof(OverlayText));
            }
        }

        public ParserViewModel(ParserInfo info, AppPreferences preferences)
        {
            _info = info;
            _preferences = preferences;
            Examples = _info.Examples.Select(example => new ParserExampleViewModel(example, preferences)).ToList();
        }

        public event PropertyChangedEventHandler? PropertyChanged;

        protected void OnPropertyChanged([CallerMemberName] string? name = null)
        {
            PropertyChanged?.Invoke(this, new PropertyChangedEventArgs(name));
        }
    }

    public class ParserExampleViewModel : INotifyPropertyChanged
    {
        private readonly ParserExample _example;
        private readonly AppPreferences _preferences;

        public string Input => _example.Input;
        public string Expected => _preferences.Language == AppLanguage.Zh ? _example.ZhExpected : _example.EnExpected;

        public ParserExampleViewModel(ParserExample example, AppPreferences preferences)
        {
            _example = example;
            _preferences = preferences;
        }

        public event PropertyChangedEventHandler? PropertyChanged;

        protected void OnPropertyChanged([CallerMemberName] string? name = null)
        {
            PropertyChanged?.Invoke(this, new PropertyChangedEventArgs(name));
        }
    }
}
