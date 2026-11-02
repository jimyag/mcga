using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using System.ComponentModel;
using System.Globalization;
using System.Linq;
using System.Runtime.CompilerServices;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Data;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Threading;
using MCGA.MCGACore;
using Brush = System.Windows.Media.Brush;

namespace MCGA
{
    public partial class ClipboardPopoverWindow : Window, INotifyPropertyChanged
    {
        private enum FocusedPane
        {
            Original,
            Parsed
        }

        public ClipboardModel Model { get; }
        public AppPreferences Preferences { get; }
        public ObservableCollection<HistoryEntryViewModel> HistoryItems { get; } = new ObservableCollection<HistoryEntryViewModel>();
        public ListCollectionView HistoryView { get; }

        private Brush _windowBackground = Brushes.White;
        private Brush _headerBackground = Brushes.White;
        private Brush _sidebarBackground = Brushes.White;
        private Brush _cardBackground = Brushes.White;
        private Brush _filterBarBackground = Brushes.White;
        private Brush _borderBrushColor = Brushes.LightGray;
        private Brush _textPrimaryBrush = Brushes.Black;
        private Brush _textSecondaryBrush = Brushes.DarkGray;
        private Brush _accentBrush = Brushes.Teal;
        private Brush _warningBrush = Brushes.DarkOrange;
        private Brush _keyCapBackground = Brushes.White;
        private Brush _hoverBackground = Brushes.WhiteSmoke;
        private Brush _selectionBackground = Brushes.LightSteelBlue;
        private Brush _badgeBackground = Brushes.WhiteSmoke;
        private Brush _quietButtonBackground = Brushes.WhiteSmoke;
        private Brush _actionPillBackground = Brushes.White;
        private Brush _embossedBackground = Brushes.WhiteSmoke;
        private Brush _pausedBannerBackground = Brushes.LightYellow;

        public Brush WindowBackground { get => _windowBackground; set => SetProperty(ref _windowBackground, value); }
        public Brush HeaderBackground { get => _headerBackground; set => SetProperty(ref _headerBackground, value); }
        public Brush SidebarBackground { get => _sidebarBackground; set => SetProperty(ref _sidebarBackground, value); }
        public Brush CardBackground { get => _cardBackground; set => SetProperty(ref _cardBackground, value); }
        public Brush FilterBarBackground { get => _filterBarBackground; set => SetProperty(ref _filterBarBackground, value); }
        public Brush BorderBrushColor { get => _borderBrushColor; set => SetProperty(ref _borderBrushColor, value); }
        public Brush TextPrimaryBrush { get => _textPrimaryBrush; set => SetProperty(ref _textPrimaryBrush, value); }
        public Brush TextSecondaryBrush { get => _textSecondaryBrush; set => SetProperty(ref _textSecondaryBrush, value); }
        public Brush AccentBrush { get => _accentBrush; set => SetProperty(ref _accentBrush, value); }
        public Brush WarningBrush { get => _warningBrush; set => SetProperty(ref _warningBrush, value); }
        public Brush KeyCapBackground { get => _keyCapBackground; set => SetProperty(ref _keyCapBackground, value); }
        public Brush HoverBackground { get => _hoverBackground; set => SetProperty(ref _hoverBackground, value); }
        public Brush SelectionBackground { get => _selectionBackground; set => SetProperty(ref _selectionBackground, value); }
        public Brush BadgeBackground { get => _badgeBackground; set => SetProperty(ref _badgeBackground, value); }
        public Brush QuietButtonBackground { get => _quietButtonBackground; set => SetProperty(ref _quietButtonBackground, value); }
        public Brush ActionPillBackground { get => _actionPillBackground; set => SetProperty(ref _actionPillBackground, value); }
        public Brush EmbossedBackground { get => _embossedBackground; set => SetProperty(ref _embossedBackground, value); }
        public Brush PausedBannerBackground { get => _pausedBannerBackground; set => SetProperty(ref _pausedBannerBackground, value); }

        private string _searchPlaceholder = "";
        private string _contentKindLabel = "";
        private string _timeRangeLabel = "";
        private string _parserCategoryLabel = "";
        private string _pauseBtnTooltip = "";
        private string _settingsTooltip = "";
        private string _closeTooltip = "";
        private string _emptyStateTitle = "";
        private string _emptyStateDesc = "";
        private string _monitoringText = "";
        private string _resumeLabel = "";
        private string _pausedBannerText = "";
        private string _noMatchingHistoryText = "";
        private string _historyCountText = "";
        private string _clearHistoryTooltip = "";
        private string _clearPromptText = "";
        private string _cancelLabel = "";
        private string _clearLabel = "";
        private string _pinActionLabel = "";
        private string _deleteTooltip = "";
        private string _copyOriginalTooltip = "";
        private string _copyResultTooltip = "";
        private string _previewUnavailableText = "";
        private string _historyParsedLabel = "";
        private string _noParsedResultsText = "";
        private string _selectHistoryEntryText = "";
        private string _selectHint = "";
        private string _switchPaneHint = "";
        private string _detailsLabel = "";
        private string _pasteActionLabel = "";
        private string _copyActionLabel = "";

        public string SearchPlaceholder { get => _searchPlaceholder; set => SetProperty(ref _searchPlaceholder, value); }
        public string ContentKindLabel { get => _contentKindLabel; set => SetProperty(ref _contentKindLabel, value); }
        public string TimeRangeLabel { get => _timeRangeLabel; set => SetProperty(ref _timeRangeLabel, value); }
        public string ParserCategoryLabel { get => _parserCategoryLabel; set => SetProperty(ref _parserCategoryLabel, value); }
        public string PauseBtnTooltip { get => _pauseBtnTooltip; set => SetProperty(ref _pauseBtnTooltip, value); }
        public string SettingsTooltip { get => _settingsTooltip; set => SetProperty(ref _settingsTooltip, value); }
        public string CloseTooltip { get => _closeTooltip; set => SetProperty(ref _closeTooltip, value); }
        public string EmptyStateTitle { get => _emptyStateTitle; set => SetProperty(ref _emptyStateTitle, value); }
        public string EmptyStateDesc { get => _emptyStateDesc; set => SetProperty(ref _emptyStateDesc, value); }
        public string MonitoringText { get => _monitoringText; set => SetProperty(ref _monitoringText, value); }
        public string ResumeLabel { get => _resumeLabel; set => SetProperty(ref _resumeLabel, value); }
        public string PausedBannerText { get => _pausedBannerText; set => SetProperty(ref _pausedBannerText, value); }
        public string NoMatchingHistoryText { get => _noMatchingHistoryText; set => SetProperty(ref _noMatchingHistoryText, value); }
        public string HistoryCountText { get => _historyCountText; set => SetProperty(ref _historyCountText, value); }
        public string ClearHistoryTooltip { get => _clearHistoryTooltip; set => SetProperty(ref _clearHistoryTooltip, value); }
        public string ClearPromptText { get => _clearPromptText; set => SetProperty(ref _clearPromptText, value); }
        public string CancelLabel { get => _cancelLabel; set => SetProperty(ref _cancelLabel, value); }
        public string ClearLabel { get => _clearLabel; set => SetProperty(ref _clearLabel, value); }
        public string PinActionLabel { get => _pinActionLabel; set => SetProperty(ref _pinActionLabel, value); }
        public string DeleteTooltip { get => _deleteTooltip; set => SetProperty(ref _deleteTooltip, value); }
        public string CopyOriginalTooltip { get => _copyOriginalTooltip; set => SetProperty(ref _copyOriginalTooltip, value); }
        public string CopyResultTooltip { get => _copyResultTooltip; set => SetProperty(ref _copyResultTooltip, value); }
        public string PreviewUnavailableText { get => _previewUnavailableText; set => SetProperty(ref _previewUnavailableText, value); }
        public string HistoryParsedLabel { get => _historyParsedLabel; set => SetProperty(ref _historyParsedLabel, value); }
        public string NoParsedResultsText { get => _noParsedResultsText; set => SetProperty(ref _noParsedResultsText, value); }
        public string SelectHistoryEntryText { get => _selectHistoryEntryText; set => SetProperty(ref _selectHistoryEntryText, value); }
        public string SelectHint { get => _selectHint; set => SetProperty(ref _selectHint, value); }
        public string SwitchPaneHint { get => _switchPaneHint; set => SetProperty(ref _switchPaneHint, value); }
        public string DetailsLabel { get => _detailsLabel; set => SetProperty(ref _detailsLabel, value); }
        public string PasteActionLabel { get => _pasteActionLabel; set => SetProperty(ref _pasteActionLabel, value); }
        public string CopyActionLabel { get => _copyActionLabel; set => SetProperty(ref _copyActionLabel, value); }

        private HistoryEntryViewModel? _selectedHistory;
        public HistoryEntryViewModel? SelectedHistory
        {
            get => _selectedHistory;
            private set
            {
                if (!SetProperty(ref _selectedHistory, value)) return;
                OnPropertyChanged(nameof(DetailVisibility));
                OnPropertyChanged(nameof(NoSelectionVisibility));
                UpdateActionLabels();
            }
        }

        public Visibility NoticeVisibility => string.IsNullOrEmpty(Model.CopyNotice) ? Visibility.Collapsed : Visibility.Visible;
        public Visibility EmptyStateVisibility => Model.History.Count == 0 ? Visibility.Visible : Visibility.Collapsed;
        public Visibility WorkspaceVisibility => Model.History.Count == 0 ? Visibility.Collapsed : Visibility.Visible;
        public Visibility DetailVisibility => SelectedHistory == null ? Visibility.Collapsed : Visibility.Visible;
        public Visibility NoSelectionVisibility => SelectedHistory == null ? Visibility.Visible : Visibility.Collapsed;
        public Visibility NoMatchingVisibility => Model.History.Count > 0 && HistoryItems.Count == 0 ? Visibility.Visible : Visibility.Collapsed;
        public Visibility SearchPlaceholderVisibility => string.IsNullOrEmpty(SearchBox.Text) ? Visibility.Visible : Visibility.Collapsed;
        public Visibility ClearSearchVisibility => string.IsNullOrEmpty(SearchBox.Text) ? Visibility.Collapsed : Visibility.Visible;
        public Visibility PausedBannerVisibility => Model.IsPaused ? Visibility.Visible : Visibility.Collapsed;
        public Visibility MonitoringDotVisibility => Model.IsPaused ? Visibility.Collapsed : Visibility.Visible;
        public Visibility PausedIconVisibility => Model.IsPaused ? Visibility.Visible : Visibility.Collapsed;
        public Visibility ClearButtonVisibility => _confirmingClear ? Visibility.Collapsed : Visibility.Visible;
        public Visibility ClearConfirmVisibility => _confirmingClear ? Visibility.Visible : Visibility.Collapsed;

        private HistoryContentKind? _kindFilter;
        private int? _dayFilter;
        private ParserCategory? _categoryFilter;
        private ulong? _selectedHistoryID;
        private int _selectedResultIndex;
        private FocusedPane _focusedPane = FocusedPane.Original;
        private bool _confirmingClear;
        private bool _updatingFilters;
        private bool _updatingHistorySelection;
        private bool _isImeComposing;

        public ClipboardPopoverWindow(ClipboardModel model, AppPreferences preferences)
        {
            Model = model;
            Preferences = preferences;
            HistoryView = (ListCollectionView)CollectionViewSource.GetDefaultView(HistoryItems);
            HistoryView.GroupDescriptions.Add(new PropertyGroupDescription(nameof(HistoryEntryViewModel.GroupTitle)));
            DataContext = this;

            InitializeComponent();
            InstallImeCompositionTracking();

            Model.PropertyChanged += Model_PropertyChanged;
            UpdateThemeAndLanguage();
            RebuildFilteredHistory();
        }

        public void UpdateThemeAndLanguage()
        {
            SearchPlaceholder = Preferences.Text(TextKey.SearchHistory);
            ContentKindLabel = Preferences.Text(TextKey.ContentKind);
            TimeRangeLabel = Preferences.Text(TextKey.TimeRange);
            ParserCategoryLabel = Preferences.Text(TextKey.ParserCategory);
            SettingsTooltip = Preferences.Text(TextKey.OpenSettings);
            CloseTooltip = Preferences.Text(TextKey.Close);
            EmptyStateTitle = Preferences.Text(TextKey.NoHistory);
            EmptyStateDesc = Preferences.Text(TextKey.EmptyHint);
            ResumeLabel = Preferences.Text(TextKey.Resume);
            PausedBannerText = Preferences.Text(TextKey.PausedBanner);
            NoMatchingHistoryText = Preferences.Text(TextKey.NoMatchingHistory);
            ClearHistoryTooltip = Preferences.Text(TextKey.ClearHistory);
            CancelLabel = Preferences.Text(TextKey.Cancel);
            ClearLabel = Preferences.Text(TextKey.Clear);
            DeleteTooltip = Preferences.Text(TextKey.DeleteHelp);
            CopyOriginalTooltip = Preferences.Text(TextKey.CopyOriginal);
            CopyResultTooltip = Preferences.Text(TextKey.CopyResult);
            PreviewUnavailableText = Preferences.Text(TextKey.PreviewUnavailable);
            HistoryParsedLabel = Preferences.Text(TextKey.HistoryParsed);
            NoParsedResultsText = Preferences.Text(TextKey.NoParsedResults);
            SelectHistoryEntryText = Preferences.Text(TextKey.SelectHistoryEntry);
            SelectHint = Preferences.Text(TextKey.SelectHint);
            SwitchPaneHint = Preferences.Text(TextKey.SwitchPaneHint);
            DetailsLabel = Preferences.Text(TextKey.Details);

            UpdatePauseState();
            PopulateFilters();
            UpdateTheme();
            RebuildFilteredHistory();
        }

        public void FocusSearch()
        {
            Dispatcher.BeginInvoke(DispatcherPriority.Input, new Action(() =>
            {
                SearchBox.Focus();
                Keyboard.Focus(SearchBox);
                SearchBox.CaretIndex = SearchBox.Text.Length;
            }));
        }

        private void UpdateTheme()
        {
            if (!AppThemeResolver.IsDark(Preferences.Theme))
            {
                WindowBackground = Brush("#EEF2F1");
                HeaderBackground = Brush("#F7FAF9");
                SidebarBackground = Brush("#E9EFEE");
                CardBackground = Brush("#F8FAFA");
                FilterBarBackground = Brush("#F7FAF9");
                BorderBrushColor = Brush("#CBD8D6");
                TextPrimaryBrush = Brush("#142122");
                TextSecondaryBrush = Brush("#4C6163");
                AccentBrush = Brush("#1A7E8C");
                WarningBrush = Brush("#B85C00");
                KeyCapBackground = Brush("#F4F7F6");
                HoverBackground = Brush("#DCE7E5");
                SelectionBackground = Brush("#B9CFEA");
                BadgeBackground = Brush("#DDE6E5");
                QuietButtonBackground = Brush("#E4EBEA");
                ActionPillBackground = Brush("#FCFDFD");
                EmbossedBackground = Brush("#EAF0EF");
                PausedBannerBackground = Brush("#FCE9D8");
            }
            else
            {
                WindowBackground = Brush("#101314");
                HeaderBackground = Brush("#172022");
                SidebarBackground = Brush("#141B1D");
                CardBackground = Brush("#1A2124");
                FilterBarBackground = Brush("#172022");
                BorderBrushColor = Brush("#324246");
                TextPrimaryBrush = Brush("#F2F7F7");
                TextSecondaryBrush = Brush("#AFC2C4");
                AccentBrush = Brush("#3FA7B6");
                WarningBrush = Brush("#F0A04B");
                KeyCapBackground = Brush("#202B2E");
                HoverBackground = Brush("#243236");
                SelectionBackground = Brush("#2D4C68");
                BadgeBackground = Brush("#243033");
                QuietButtonBackground = Brush("#263236");
                ActionPillBackground = Brush("#182124");
                EmbossedBackground = Brush("#20292C");
                PausedBannerBackground = Brush("#3A2918");
            }
        }

        private static SolidColorBrush Brush(string color)
        {
            var brush = new SolidColorBrush((Color)ColorConverter.ConvertFromString(color));
            brush.Freeze();
            return brush;
        }

        private void UpdatePauseState()
        {
            PauseBtnTooltip = Preferences.Text(Model.IsPaused ? TextKey.Resume : TextKey.Pause);
            MonitoringText = Preferences.Text(Model.IsPaused ? TextKey.Paused : TextKey.Monitoring);
            PausedBannerText = Preferences.Text(TextKey.PausedBanner);
            OnPropertyChanged(nameof(PausedBannerVisibility));
            OnPropertyChanged(nameof(MonitoringDotVisibility));
            OnPropertyChanged(nameof(PausedIconVisibility));
        }

        private void PopulateFilters()
        {
            _updatingFilters = true;
            var kindOptions = new[]
            {
                new KindFilterOption(null, Preferences.Text(TextKey.All)),
                new KindFilterOption(HistoryContentKind.Text, Preferences.Text(TextKey.KindText)),
                new KindFilterOption(HistoryContentKind.Image, Preferences.Text(TextKey.KindImage)),
                new KindFilterOption(HistoryContentKind.File, Preferences.Text(TextKey.KindFile))
            }.ToList();

            var dayOptions = new[]
            {
                new DayFilterOption(null, Preferences.Text(TextKey.All)),
                new DayFilterOption(1, Preferences.Text(TextKey.Today)),
                new DayFilterOption(7, Preferences.Format(TextKey.LastDays, 7)),
                new DayFilterOption(30, Preferences.Format(TextKey.LastDays, 30))
            }.ToList();

            var categoryOptions = new List<CategoryFilterOption>
            {
                new CategoryFilterOption(null, Preferences.Text(TextKey.All), "\uE71D")
            };
            foreach (var category in Enum.GetValues<ParserCategory>())
            {
                categoryOptions.Add(new CategoryFilterOption(category, CategoryLabel(category), CategoryGlyph(category)));
            }

            KindFilterBox.ItemsSource = kindOptions;
            TimeFilterBox.ItemsSource = dayOptions;
            CategoryFilterBox.ItemsSource = categoryOptions;
            KindFilterBox.SelectedIndex = Math.Max(0, kindOptions.FindIndex(option => option.Value == _kindFilter));
            TimeFilterBox.SelectedIndex = Math.Max(0, dayOptions.FindIndex(option => option.Value == _dayFilter));
            CategoryFilterBox.SelectedIndex = Math.Max(0, categoryOptions.FindIndex(option => option.Value == _categoryFilter));
            _updatingFilters = false;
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

        private static string CategoryGlyph(ParserCategory category)
        {
            return category switch
            {
                ParserCategory.Custom => "\uE943",
                ParserCategory.Generator => "\uE945",
                ParserCategory.Identifier => "\uE8D7",
                ParserCategory.Network => "\uE968",
                ParserCategory.Time => "\uE823",
                ParserCategory.DataFormat => "\uE943",
                _ => "\uE8A5"
            };
        }

        private void Model_PropertyChanged(object? sender, PropertyChangedEventArgs e)
        {
            switch (e.PropertyName)
            {
                case nameof(ClipboardModel.History):
                    RebuildFilteredHistory();
                    break;
                case nameof(ClipboardModel.CopyNotice):
                    OnPropertyChanged(nameof(NoticeVisibility));
                    break;
                case nameof(ClipboardModel.IsPaused):
                    UpdatePauseState();
                    break;
            }
        }

        private void RebuildFilteredHistory()
        {
            ulong? selectedID = _selectedHistoryID;
            var entries = FilteredEntries().ToList();

            _updatingHistorySelection = true;
            HistoryItems.Clear();
            for (int index = 0; index < entries.Count; index++)
            {
                HistoryItems.Add(new HistoryEntryViewModel(
                    entries[index],
                    Preferences,
                    Model,
                    index < 9 ? $"Ctrl+{index + 1}" : null));
            }
            HistoryView.Refresh();
            _updatingHistorySelection = false;

            var selected = entries.Count == 0
                ? null
                : HistoryItems.FirstOrDefault(item => item.Id == selectedID) ?? HistoryItems[0];
            _selectedHistoryID = selected?.Id;

            _updatingHistorySelection = true;
            HistoryList.SelectedItem = selected;
            _updatingHistorySelection = false;
            SelectedHistory = selected;
            _selectedResultIndex = 0;
            ResultsList.SelectedIndex = selected != null && _focusedPane == FocusedPane.Parsed && selected.Results.Count > 0 ? 0 : -1;

            if (selected != null)
            {
                HistoryList.ScrollIntoView(selected);
            }

            HistoryCountText = Preferences.Format(TextKey.HistoryCount, entries.Count);
            int clearable = Model.History.Count(entry => !entry.IsPinned);
            ClearPromptText = Preferences.Format(TextKey.ClearHistoryPrompt, clearable);
            ClearHistoryButton.IsEnabled = clearable > 0;
            UpdateActionLabels();
            OnPropertyChanged(nameof(EmptyStateVisibility));
            OnPropertyChanged(nameof(WorkspaceVisibility));
            OnPropertyChanged(nameof(NoMatchingVisibility));
            OnPropertyChanged(nameof(DetailVisibility));
            OnPropertyChanged(nameof(NoSelectionVisibility));
        }

        private IEnumerable<HistoryEntry> FilteredEntries()
        {
            string query = SearchBox?.Text?.Trim() ?? "";
            DateTime? since = _dayFilter.HasValue
                ? DateTime.Today.AddDays(1 - _dayFilter.Value)
                : null;

            return Model.History.Where(entry =>
                (!_kindFilter.HasValue || entry.Kind == _kindFilter.Value)
                && (!since.HasValue || entry.Timestamp >= since.Value)
                && (!_categoryFilter.HasValue || entry.Results.Any(result => Model.CategoryFor(result.ParserName) == _categoryFilter.Value))
                && (query.Length == 0 || Matches(entry, query)));
        }

        private static bool Matches(HistoryEntry entry, string query)
        {
            var fields = new List<string?>
            {
                entry.OriginalContent,
                entry.OriginalPreview,
                entry.Attachment?.FileName,
                entry.Attachment?.FilePath,
                entry.Attachment?.FileType,
                entry.Attachment?.TextPreview
            };
            foreach (var result in entry.Results)
            {
                fields.Add(result.ParserName);
                fields.Add(result.Parsed);
                fields.Add(result.Details);
            }
            return fields.Where(value => !string.IsNullOrEmpty(value))
                .Any(value => value!.IndexOf(query, StringComparison.CurrentCultureIgnoreCase) >= 0);
        }

        private void SearchBox_TextChanged(object sender, TextChangedEventArgs e)
        {
            OnPropertyChanged(nameof(SearchPlaceholderVisibility));
            OnPropertyChanged(nameof(ClearSearchVisibility));
            RebuildFilteredHistory();
        }

        private void KindFilterBox_SelectionChanged(object sender, SelectionChangedEventArgs e)
        {
            if (_updatingFilters) return;
            _kindFilter = (KindFilterBox.SelectedItem as KindFilterOption)?.Value;
            RebuildFilteredHistory();
        }

        private void TimeFilterBox_SelectionChanged(object sender, SelectionChangedEventArgs e)
        {
            if (_updatingFilters) return;
            _dayFilter = (TimeFilterBox.SelectedItem as DayFilterOption)?.Value;
            RebuildFilteredHistory();
        }

        private void CategoryFilterBox_SelectionChanged(object sender, SelectionChangedEventArgs e)
        {
            if (_updatingFilters) return;
            _categoryFilter = (CategoryFilterBox.SelectedItem as CategoryFilterOption)?.Value;
            RebuildFilteredHistory();
        }

        private void HistoryList_SelectionChanged(object sender, SelectionChangedEventArgs e)
        {
            if (_updatingHistorySelection) return;
            if (HistoryList.SelectedItem is not HistoryEntryViewModel selected) return;
            _selectedHistoryID = selected.Id;
            _selectedResultIndex = 0;
            _focusedPane = FocusedPane.Original;
            SelectedHistory = selected;
            _updatingHistorySelection = true;
            ResultsList.SelectedIndex = -1;
            _updatingHistorySelection = false;
            UpdateActionLabels();
        }

        private void ResultsList_SelectionChanged(object sender, SelectionChangedEventArgs e)
        {
            if (_updatingHistorySelection) return;
            _selectedResultIndex = Math.Max(ResultsList.SelectedIndex, 0);
            if (ResultsList.SelectedItem != null)
            {
                _focusedPane = FocusedPane.Parsed;
                UpdateActionLabels();
            }
        }

        private void UpdateActionLabels()
        {
            bool parsed = _focusedPane == FocusedPane.Parsed;
            PasteActionLabel = Preferences.Text(parsed ? TextKey.PasteResult : TextKey.PasteOriginal);
            CopyActionLabel = Preferences.Text(parsed ? TextKey.CopyResult : TextKey.CopyOriginal);
            PinActionLabel = Preferences.Text(SelectedHistory?.Source.IsPinned == true ? TextKey.Unpin : TextKey.Pin);
            OnPropertyChanged(nameof(PinActionLabel));
        }

        private void BtnPause_Click(object sender, RoutedEventArgs e)
        {
            Model.TogglePaused();
        }

        private void BtnSettings_Click(object sender, RoutedEventArgs e)
        {
            Hide();
            ((App)Application.Current).ShowSettings();
        }

        private void BtnClose_Click(object sender, RoutedEventArgs e)
        {
            Hide();
        }

        private void BtnClearSearch_Click(object sender, RoutedEventArgs e)
        {
            SearchBox.Clear();
            FocusSearch();
        }

        private void BtnClearHistory_Click(object sender, RoutedEventArgs e)
        {
            _confirmingClear = true;
            OnPropertyChanged(nameof(ClearButtonVisibility));
            OnPropertyChanged(nameof(ClearConfirmVisibility));
        }

        private void BtnCancelClear_Click(object sender, RoutedEventArgs e)
        {
            _confirmingClear = false;
            OnPropertyChanged(nameof(ClearButtonVisibility));
            OnPropertyChanged(nameof(ClearConfirmVisibility));
        }

        private void BtnConfirmClear_Click(object sender, RoutedEventArgs e)
        {
            _confirmingClear = false;
            _selectedHistoryID = null;
            Model.ClearHistory();
            OnPropertyChanged(nameof(ClearButtonVisibility));
            OnPropertyChanged(nameof(ClearConfirmVisibility));
        }

        private void BtnPin_Click(object sender, RoutedEventArgs e)
        {
            if (SelectedHistory == null) return;
            Model.SetPinned(SelectedHistory.Id, !SelectedHistory.Source.IsPinned);
        }

        private void BtnDelete_Click(object sender, RoutedEventArgs e)
        {
            DeleteSelected();
        }

        private void DeleteSelected()
        {
            if (SelectedHistory == null) return;
            int index = HistoryItems.IndexOf(SelectedHistory);
            var neighbor = index + 1 < HistoryItems.Count
                ? HistoryItems[index + 1]
                : index > 0
                    ? HistoryItems[index - 1]
                    : null;
            _selectedHistoryID = neighbor?.Id;
            Model.DeleteHistoryEntry(SelectedHistory.Id);
        }

        private void BtnCopyOriginal_Click(object sender, RoutedEventArgs e)
        {
            if (SelectedHistory != null)
            {
                Model.CopyHistoryOriginal(SelectedHistory.Source);
            }
        }

        private void BtnCopyHistoryResult_Click(object sender, RoutedEventArgs e)
        {
            if (SelectedHistory != null
                && sender is Button button
                && button.DataContext is HistoryResult result)
            {
                Model.CopyHistoryResult(SelectedHistory.Source, result);
            }
        }

        private void BtnCopyAction_Click(object sender, RoutedEventArgs e)
        {
            CopyCurrent();
        }

        private void BtnPaste_Click(object sender, RoutedEventArgs e)
        {
            PasteCurrent();
        }

        private void CopyCurrent()
        {
            if (SelectedHistory == null) return;
            var result = _focusedPane == FocusedPane.Parsed
                ? ResultsList.SelectedItem as HistoryResult ?? SelectedHistory.Results.FirstOrDefault()
                : null;
            if (_focusedPane == FocusedPane.Parsed && result != null)
            {
                Model.CopyHistoryResult(SelectedHistory.Source, result);
            }
            else
            {
                Model.CopyHistoryOriginal(SelectedHistory.Source);
            }
        }

        private void PasteCurrent()
        {
            if (SelectedHistory == null) return;
            var result = _focusedPane == FocusedPane.Parsed
                ? ResultsList.SelectedItem as HistoryResult ?? SelectedHistory.Results.FirstOrDefault()
                : null;
            Hide();
            if (_focusedPane == FocusedPane.Parsed && result != null)
            {
                Model.PasteHistoryResult(SelectedHistory.Source, result);
            }
            else
            {
                Model.PasteHistoryOriginal(SelectedHistory.Source);
            }
        }

        private void Window_Deactivated(object sender, EventArgs e)
        {
            Hide();
        }

        private void Window_Loaded(object sender, RoutedEventArgs e)
        {
            FocusSearch();
        }

        private void Window_PreviewKeyDown(object sender, KeyEventArgs e)
        {
            if (_isImeComposing) return;

            bool control = (Keyboard.Modifiers & ModifierKeys.Control) != 0;
            bool shift = (Keyboard.Modifiers & ModifierKeys.Shift) != 0;
            int step = shift ? -1 : 1;

            if (control && e.Key >= Key.D1 && e.Key <= Key.D9)
            {
                int index = e.Key - Key.D1;
                if (index < HistoryItems.Count)
                {
                    PasteEntry(HistoryItems[index]);
                }
                e.Handled = true;
                return;
            }

            if (control && e.Key == Key.T)
            {
                MoveDayFilter(step);
                e.Handled = true;
                return;
            }
            if (control && e.Key == Key.P)
            {
                MoveCategoryFilter(step);
                e.Handled = true;
                return;
            }
            if (e.Key == Key.Tab)
            {
                MoveKindFilter(step);
                e.Handled = true;
                return;
            }
            if (e.Key == Key.Escape)
            {
                Hide();
                e.Handled = true;
                return;
            }
            if (e.Key == Key.Enter)
            {
                if (control) CopyCurrent();
                else PasteCurrent();
                e.Handled = true;
                return;
            }
            if (control && e.Key == Key.Back)
            {
                DeleteSelected();
                e.Handled = true;
                return;
            }
            if (e.Key == Key.Left)
            {
                _focusedPane = FocusedPane.Original;
                UpdateActionLabels();
                e.Handled = true;
                return;
            }
            if (e.Key == Key.Right)
            {
                _focusedPane = FocusedPane.Parsed;
                if (SelectedHistory?.Results.Count > 0)
                {
                    _updatingHistorySelection = true;
                    ResultsList.SelectedIndex = Math.Max(_selectedResultIndex, 0);
                    _updatingHistorySelection = false;
                }
                UpdateActionLabels();
                e.Handled = true;
                return;
            }
            if (e.Key == Key.Up)
            {
                MoveSelection(-1);
                e.Handled = true;
                return;
            }
            if (e.Key == Key.Down)
            {
                MoveSelection(1);
                e.Handled = true;
            }
        }

        private void PasteEntry(HistoryEntryViewModel entry)
        {
            _selectedHistoryID = entry.Id;
            Hide();
            Model.PasteHistoryOriginal(entry.Source);
        }

        private void MoveSelection(int offset)
        {
            if (HistoryItems.Count == 0) return;
            if (_focusedPane == FocusedPane.Parsed && SelectedHistory?.Results.Count > 0)
            {
                int next = Math.Clamp(_selectedResultIndex + offset, 0, SelectedHistory.Results.Count - 1);
                _selectedResultIndex = next;
                _updatingHistorySelection = true;
                ResultsList.SelectedIndex = next;
                _updatingHistorySelection = false;
                UpdateActionLabels();
                return;
            }

            int current = SelectedHistory == null ? -1 : HistoryItems.IndexOf(SelectedHistory);
            int nextIndex = Math.Clamp(current + offset, 0, HistoryItems.Count - 1);
            var nextEntry = HistoryItems[nextIndex];
            _selectedHistoryID = nextEntry.Id;
            _updatingHistorySelection = true;
            HistoryList.SelectedItem = nextEntry;
            _updatingHistorySelection = false;
            SelectedHistory = nextEntry;
            _selectedResultIndex = 0;
            HistoryList.ScrollIntoView(nextEntry);
            UpdateActionLabels();
        }

        private void MoveKindFilter(int offset)
        {
            var values = new HistoryContentKind?[]
            {
                null,
                HistoryContentKind.Text,
                HistoryContentKind.Image,
                HistoryContentKind.File
            };
            _kindFilter = Step(_kindFilter, values, offset);
            _updatingFilters = true;
            KindFilterBox.SelectedIndex = Array.IndexOf(values, _kindFilter);
            _updatingFilters = false;
            RebuildFilteredHistory();
        }

        private void MoveDayFilter(int offset)
        {
            var values = new int?[] { null, 1, 7, 30 };
            _dayFilter = Step(_dayFilter, values, offset);
            _updatingFilters = true;
            TimeFilterBox.SelectedIndex = Array.IndexOf(values, _dayFilter);
            _updatingFilters = false;
            RebuildFilteredHistory();
        }

        private void MoveCategoryFilter(int offset)
        {
            var values = new ParserCategory?[]
            {
                null,
                ParserCategory.Custom,
                ParserCategory.Generator,
                ParserCategory.Identifier,
                ParserCategory.Network,
                ParserCategory.Time,
                ParserCategory.DataFormat,
                ParserCategory.Text
            };
            _categoryFilter = Step(_categoryFilter, values, offset);
            _updatingFilters = true;
            CategoryFilterBox.SelectedIndex = Array.IndexOf(values, _categoryFilter);
            _updatingFilters = false;
            RebuildFilteredHistory();
        }

        private static T Step<T>(T value, IReadOnlyList<T> values, int offset)
        {
            int index = 0;
            for (int i = 0; i < values.Count; i++)
            {
                if (EqualityComparer<T>.Default.Equals(values[i], value))
                {
                    index = i;
                    break;
                }
            }
            int next = (index + offset + values.Count) % values.Count;
            return values[next];
        }

        private void InstallImeCompositionTracking()
        {
            TextCompositionManager.AddPreviewTextInputStartHandler(this, (_, _) => _isImeComposing = true);
            TextCompositionManager.AddPreviewTextInputUpdateHandler(this, (_, _) => _isImeComposing = true);
            TextCompositionManager.AddPreviewTextInputHandler(this, (_, _) => _isImeComposing = false);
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

    public sealed class KindFilterOption
    {
        public HistoryContentKind? Value { get; }
        public string Label { get; }

        public KindFilterOption(HistoryContentKind? value, string label)
        {
            Value = value;
            Label = label;
        }

        public override string ToString() => Label;
    }

    public sealed class DayFilterOption
    {
        public int? Value { get; }
        public string Label { get; }

        public DayFilterOption(int? value, string label)
        {
            Value = value;
            Label = label;
        }

        public override string ToString() => Label;
    }

    public sealed class CategoryFilterOption
    {
        public ParserCategory? Value { get; }
        public string Label { get; }
        public string Glyph { get; }

        public CategoryFilterOption(ParserCategory? value, string label, string glyph)
        {
            Value = value;
            Label = label;
            Glyph = glyph;
        }

        public override string ToString() => Label;
    }

    public sealed class HistoryEntryViewModel
    {
        public HistoryEntry Source { get; }
        public ulong Id => Source.Id;
        public List<HistoryResult> Results => Source.Results;
        public Visibility ResultsVisibility => Results.Count > 0 ? Visibility.Visible : Visibility.Collapsed;
        public Visibility NoResultsVisibility => Results.Count == 0 ? Visibility.Visible : Visibility.Collapsed;
        public Visibility ResultsSectionVisibility => Source.Attachment == null ? Visibility.Visible : Visibility.Collapsed;
        public Visibility KindSummaryVisibility => Source.Attachment == null ? Visibility.Visible : Visibility.Collapsed;
        public Visibility PinnedVisibility => Source.IsPinned ? Visibility.Visible : Visibility.Collapsed;
        public Visibility ShortcutVisibility => string.IsNullOrEmpty(ShortcutText) ? Visibility.Collapsed : Visibility.Visible;
        public Visibility TextVisibility => Source.Kind == HistoryContentKind.Text && Source.Attachment == null ? Visibility.Visible : Visibility.Collapsed;
        public Visibility AttachmentVisibility => Source.Attachment == null ? Visibility.Collapsed : Visibility.Visible;
        public Visibility FileNameVisibility => string.IsNullOrEmpty(Source.Attachment?.FileName) ? Visibility.Collapsed : Visibility.Visible;
        public Visibility FilePathVisibility => string.IsNullOrEmpty(Source.Attachment?.FilePath) ? Visibility.Collapsed : Visibility.Visible;
        public Visibility ImageVisibility => Source.Attachment?.PreviewKind == HistoryPreviewKind.Image
            && !string.IsNullOrEmpty(Source.Attachment.AssetPath)
            ? Visibility.Visible
            : Visibility.Collapsed;
        public Visibility TextPreviewVisibility => Source.Attachment?.PreviewKind == HistoryPreviewKind.Text
            && !string.IsNullOrEmpty(Source.Attachment.TextPreview)
            ? Visibility.Visible
            : Visibility.Collapsed;
        public Visibility NoPreviewVisibility => Source.Attachment?.PreviewKind == HistoryPreviewKind.None
            ? Visibility.Visible
            : Visibility.Collapsed;

        public string ShortcutText { get; }
        public string Title { get; }
        public string Subtitle { get; }
        public string GroupTitle { get; }
        public string IconGlyph { get; }
        public string OriginalMeta { get; }
        public string KindSummary { get; }
        public string OriginalDisplayText { get; }
        public string FileName => Source.Attachment?.FileName ?? "";
        public string FilePath => Source.Attachment?.FilePath ?? "";
        public string ImagePath => Source.Attachment?.AssetPath ?? "";
        public string TextPreview => Source.Attachment?.TextPreview ?? "";
        public string VideoContent => Source.OriginalContent ?? Source.OriginalPreview;
        public string ResultCountText => Source.Results.Count == 0 ? "" : Source.Results.Count.ToString(CultureInfo.CurrentCulture);

        public HistoryEntryViewModel(HistoryEntry source, AppPreferences preferences, ClipboardModel model, string? shortcut)
        {
            Source = source;
            ShortcutText = shortcut ?? "";
            Title = RowTitle(source, preferences);
            Subtitle = $"{KindSummaryText(source, preferences, model)} · {RelativeTime(source.Timestamp, preferences)}";
            GroupTitle = GroupTitleText(source, preferences);
            IconGlyph = IconFor(source, model);
            OriginalMeta = OriginalMetaText(source, preferences);
            KindSummary = KindSummaryText(source, preferences, model);
            OriginalDisplayText = source.Kind == HistoryContentKind.Text && source.Attachment == null
                ? Limit(source.OriginalContent ?? source.OriginalPreview, 4000)
                : "";
        }

        private static string RowTitle(HistoryEntry entry, AppPreferences preferences)
        {
            return entry.Kind switch
            {
                HistoryContentKind.Image => preferences.Text(TextKey.KindImage),
                HistoryContentKind.File => entry.Attachment?.FileName ?? entry.OriginalPreview,
                _ => Limit(string.Join(" ", entry.OriginalPreview.Split((char[]?)null, StringSplitOptions.RemoveEmptyEntries)), 72)
            };
        }

        private static string KindSummaryText(HistoryEntry entry, AppPreferences preferences, ClipboardModel model)
        {
            if (entry.Results.Count > 0)
            {
                var names = entry.Results.Select(result => result.ParserName).ToList();
                string first = names[0];
                int repeats = names.Count(name => name == first);
                int others = names.Distinct().Count() - 1;
                return first + (repeats > 1 ? $" x{repeats}" : "") + (others > 0 ? $" +{others}" : "");
            }
            return entry.Kind switch
            {
                HistoryContentKind.Image when entry.Attachment?.ImageWidth is int width && entry.Attachment?.ImageHeight is int height
                    => $"{width} x {height}",
                HistoryContentKind.Image => preferences.Text(TextKey.KindImage),
                HistoryContentKind.File => entry.Attachment?.FileType ?? preferences.Text(TextKey.KindFile),
                _ => preferences.Text(TextKey.KindText)
            };
        }

        private static string OriginalMetaText(HistoryEntry entry, AppPreferences preferences)
        {
            var parts = new List<string> { preferences.Text(TextKey.HistoryOriginal) };
            if (entry.Attachment != null)
            {
                string kind = entry.Kind == HistoryContentKind.Image
                    ? preferences.Text(TextKey.KindImage)
                    : entry.Attachment.FileType ?? preferences.Text(TextKey.KindFile);
                parts.Add(kind);
                if (entry.Attachment.FileSize is long size)
                {
                    parts.Add(FormatFileSize(size));
                }
                if (entry.Attachment.ImageWidth is int width && entry.Attachment.ImageHeight is int height)
                {
                    parts.Add($"{width} x {height}");
                }
            }
            else if (entry.OriginalContentTruncated != true)
            {
                parts.Add(preferences.Format(TextKey.CharacterCount, (entry.OriginalContent ?? entry.OriginalPreview).Length));
            }
            parts.Add(TimestampText(entry.Timestamp, preferences));
            return string.Join(" · ", parts);
        }

        private static string GroupTitleText(HistoryEntry entry, AppPreferences preferences)
        {
            if (entry.IsPinned) return preferences.Text(TextKey.Pinned);
            if (entry.Timestamp.Date == DateTime.Today) return preferences.Text(TextKey.Today);
            if (entry.Timestamp.Date == DateTime.Today.AddDays(-1)) return preferences.Text(TextKey.Yesterday);
            return entry.Timestamp.ToString("yyyy-MM-dd", CultureInfo.CurrentCulture);
        }

        private static string RelativeTime(DateTime timestamp, AppPreferences preferences)
        {
            if (timestamp.Date != DateTime.Today)
            {
                return timestamp.ToString("HH:mm", CultureInfo.CurrentCulture);
            }
            var elapsed = DateTime.Now - timestamp;
            if (elapsed.TotalMinutes < 1) return preferences.Text(TextKey.JustNow);
            if (elapsed.TotalMinutes < 60)
            {
                int minutes = Math.Max(1, (int)elapsed.TotalMinutes);
                return preferences.Language == AppLanguage.Zh ? $"{minutes} 分钟前" : $"{minutes} min ago";
            }
            int hours = Math.Max(1, (int)elapsed.TotalHours);
            return preferences.Language == AppLanguage.Zh ? $"{hours} 小时前" : $"{hours} hr ago";
        }

        private static string TimestampText(DateTime timestamp, AppPreferences preferences)
        {
            if (timestamp.Date == DateTime.Today)
            {
                return $"{preferences.Text(TextKey.Today)} {timestamp:HH:mm:ss}";
            }
            if (timestamp.Date == DateTime.Today.AddDays(-1))
            {
                return $"{preferences.Text(TextKey.Yesterday)} {timestamp:HH:mm:ss}";
            }
            return timestamp.ToString("yyyy-MM-dd HH:mm:ss", CultureInfo.CurrentCulture);
        }

        private static string IconFor(HistoryEntry entry, ClipboardModel model)
        {
            if (entry.Kind == HistoryContentKind.Image) return "\uEB9F";
            if (entry.Kind == HistoryContentKind.File) return "\uE8A5";
            if (entry.Results.Count == 0) return "\uE8A5";
            return model.CategoryFor(entry.Results[0].ParserName) switch
            {
                ParserCategory.Custom => "\uE943",
                ParserCategory.Generator => "\uE945",
                ParserCategory.Identifier => "\uE8D7",
                ParserCategory.Network => "\uE968",
                ParserCategory.Time => "\uE823",
                ParserCategory.DataFormat => "\uE943",
                _ => "\uE8A5"
            };
        }

        private static string FormatFileSize(long bytes)
        {
            string[] units = { "B", "KB", "MB", "GB", "TB" };
            double value = bytes;
            int unit = 0;
            while (value >= 1024 && unit < units.Length - 1)
            {
                value /= 1024;
                unit++;
            }
            return unit == 0 ? $"{bytes} B" : $"{value:0.#} {units[unit]}";
        }

        private static string Limit(string value, int length)
        {
            return value.Length <= length ? value : value.Substring(0, length);
        }
    }
}
