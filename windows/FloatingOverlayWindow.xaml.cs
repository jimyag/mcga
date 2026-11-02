using System;
using System.Collections.Generic;
using System.ComponentModel;
using System.Linq;
using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Interop;
using System.Windows.Media;
using System.Windows.Media.Animation;
using System.Windows.Threading;
using MCGA.MCGACore;
using Brush = System.Windows.Media.Brush;
using MouseEventArgs = System.Windows.Input.MouseEventArgs;

namespace MCGA
{
    public partial class FloatingOverlayWindow : Window, INotifyPropertyChanged
    {
        public string ContentRaw { get; }
        public List<ParseResult> Results { get; }
        public AppPreferences Preferences { get; }

        private Brush _windowBackground = Brushes.White;
        private Brush _headerBackground = Brushes.White;
        private Brush _cardBackground = Brushes.White;
        private Brush _borderBrushColor = Brushes.LightGray;
        private Brush _textPrimaryBrush = Brushes.Black;
        private Brush _textSecondaryBrush = Brushes.DarkGray;
        private Brush _accentBrush = Brushes.Teal;
        private Brush _badgeBackground = Brushes.WhiteSmoke;
        private Brush _parserBadgeBackground = Brushes.AliceBlue;
        private Brush _embossedBackground = Brushes.WhiteSmoke;

        public Brush WindowBackground { get => _windowBackground; set => SetProperty(ref _windowBackground, value); }
        public Brush HeaderBackground { get => _headerBackground; set => SetProperty(ref _headerBackground, value); }
        public Brush CardBackground { get => _cardBackground; set => SetProperty(ref _cardBackground, value); }
        public Brush BorderBrushColor { get => _borderBrushColor; set => SetProperty(ref _borderBrushColor, value); }
        public Brush TextPrimaryBrush { get => _textPrimaryBrush; set => SetProperty(ref _textPrimaryBrush, value); }
        public Brush TextSecondaryBrush { get => _textSecondaryBrush; set => SetProperty(ref _textSecondaryBrush, value); }
        public Brush AccentBrush { get => _accentBrush; set => SetProperty(ref _accentBrush, value); }
        public Brush BadgeBackground { get => _badgeBackground; set => SetProperty(ref _badgeBackground, value); }
        public Brush ParserBadgeBackground { get => _parserBadgeBackground; set => SetProperty(ref _parserBadgeBackground, value); }
        public Brush EmbossedBackground { get => _embossedBackground; set => SetProperty(ref _embossedBackground, value); }

        private string _headerText = "";
        private string _headerIconGlyph = "\uE8A5";
        private string _historyTooltip = "";
        private string _copyFirstTooltip = "";
        private string _copyResultTooltip = "";
        private string _closeTooltip = "";

        public string HeaderText { get => _headerText; set => SetProperty(ref _headerText, value); }
        public string HeaderIconGlyph { get => _headerIconGlyph; set => SetProperty(ref _headerIconGlyph, value); }
        public string HistoryTooltip { get => _historyTooltip; set => SetProperty(ref _historyTooltip, value); }
        public string CopyFirstTooltip { get => _copyFirstTooltip; set => SetProperty(ref _copyFirstTooltip, value); }
        public string CopyResultTooltip { get => _copyResultTooltip; set => SetProperty(ref _copyResultTooltip, value); }
        public string CloseTooltip { get => _closeTooltip; set => SetProperty(ref _closeTooltip, value); }

        private readonly DispatcherTimer _dismissTimer;
        private bool _isMouseOver;
        private bool _isFadingOut;

        [DllImport("user32.dll")]
        private static extern int GetWindowLong(IntPtr hwnd, int index);

        [DllImport("user32.dll")]
        private static extern int SetWindowLong(IntPtr hwnd, int index, int newStyle);

        private const int GWL_EXSTYLE = -20;
        private const int WS_EX_NOACTIVATE = 0x08000000;

        public FloatingOverlayWindow(string content, List<ParseResult> results, AppPreferences preferences)
        {
            ContentRaw = content;
            Results = results;
            Preferences = preferences;
            DataContext = this;

            InitializeComponent();

            _dismissTimer = new DispatcherTimer(DispatcherPriority.Normal)
            {
                Interval = TimeSpan.FromSeconds(Math.Clamp(preferences.OverlaySeconds, 1, 60))
            };
            _dismissTimer.Tick += DismissTimer_Tick;

            UpdateThemeAndLanguage();
            FitToScreen();
        }

        protected override void OnSourceInitialized(EventArgs e)
        {
            base.OnSourceInitialized(e);
            var helper = new WindowInteropHelper(this);
            int exStyle = GetWindowLong(helper.Handle, GWL_EXSTYLE);
            SetWindowLong(helper.Handle, GWL_EXSTYLE, exStyle | WS_EX_NOACTIVATE);
        }

        public void StartTimer()
        {
            _dismissTimer.Start();
        }

        public void SetMaximumHeight(double height)
        {
            MaxHeight = Math.Max(180, height);
            ContentScroller.MaxHeight = Math.Max(120, MaxHeight - 52);
        }

        public void UpdateThemeAndLanguage()
        {
            string preview = ContentRaw.Replace("\r", " ").Replace("\n", " ");
            HeaderText = preview.Length > 64 ? preview.Substring(0, 64) + "..." : preview;
            HeaderIconGlyph = GlyphFor(Results.FirstOrDefault());
            HistoryTooltip = Preferences.Text(TextKey.History);
            CopyFirstTooltip = Preferences.Text(TextKey.CopyFirstResult);
            CopyResultTooltip = Preferences.Text(TextKey.CopyResult);
            CloseTooltip = Preferences.Text(TextKey.Close);

            if (!AppThemeResolver.IsDark(Preferences.Theme))
            {
                WindowBackground = Brush("#F4F7F6");
                HeaderBackground = Brush("#F7FAF9");
                CardBackground = Brush("#FBFDFD");
                BorderBrushColor = Brush("#CBD8D6");
                TextPrimaryBrush = Brush("#142122");
                TextSecondaryBrush = Brush("#4C6163");
                AccentBrush = Brush("#1A7E8C");
                BadgeBackground = Brush("#E2EAE9");
                ParserBadgeBackground = Brush("#DDEBF2");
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
                AccentBrush = Brush("#63C3D0");
                BadgeBackground = Brush("#243033");
                ParserBadgeBackground = Brush("#19333B");
                EmbossedBackground = Brush("#20292C");
            }
        }

        private string GlyphFor(ParseResult? result)
        {
            if (result == null) return "\uE8A5";
            return ((App)Application.Current).Model.CategoryFor(result.ParserName) switch
            {
                ParserCategory.Generator => "\uE945",
                ParserCategory.Identifier => "\uE8D7",
                ParserCategory.Network => "\uE968",
                ParserCategory.Time => "\uE823",
                ParserCategory.DataFormat => "\uE943",
                ParserCategory.Custom => "\uE943",
                _ => "\uE8A5"
            };
        }

        private void FitToScreen()
        {
            double workHeight = SystemParameters.WorkArea.Height;
            MaxHeight = Math.Max(260, workHeight * 0.72);
            ContentScroller.MaxHeight = Math.Max(180, workHeight * 0.5 - 52);
        }

        private static SolidColorBrush Brush(string color)
        {
            var brush = new SolidColorBrush((Color)ColorConverter.ConvertFromString(color));
            brush.Freeze();
            return brush;
        }

        private void DismissTimer_Tick(object? sender, EventArgs e)
        {
            if (!_isMouseOver)
            {
                StartFadeOut();
            }
        }

        private void StartFadeOut()
        {
            if (_isFadingOut) return;
            _isFadingOut = true;
            _dismissTimer.Stop();

            var animation = new DoubleAnimation(0.0, TimeSpan.FromMilliseconds(240));
            animation.Completed += (_, _) => ((App)Application.Current).RemoveOverlay(this);
            BeginAnimation(OpacityProperty, animation);
        }

        private void Window_Loaded(object sender, RoutedEventArgs e)
        {
            FitToScreen();
            Opacity = 0.0;
            BeginAnimation(OpacityProperty, new DoubleAnimation(1.0, TimeSpan.FromMilliseconds(180)));
            ((App)Application.Current).RepositionOverlays();
        }

        private void Window_MouseEnter(object sender, MouseEventArgs e)
        {
            _isMouseOver = true;
            _dismissTimer.Stop();
        }

        private void Window_MouseLeave(object sender, MouseEventArgs e)
        {
            _isMouseOver = false;
            _dismissTimer.Interval = TimeSpan.FromSeconds(2);
            _dismissTimer.Start();
        }

        private void BtnHistory_Click(object sender, RoutedEventArgs e)
        {
            ((App)Application.Current).ShowPopover();
        }

        private void BtnCopyFirst_Click(object sender, RoutedEventArgs e)
        {
            var first = Results.FirstOrDefault();
            if (first == null) return;
            var model = ((App)Application.Current).Model;
            model.Copy(model.ContentFor(first), parseAndRecord: true);
        }

        private void BtnCopyResult_Click(object sender, RoutedEventArgs e)
        {
            if (sender is Button button && button.DataContext is ParseResult result)
            {
                var model = ((App)Application.Current).Model;
                model.Copy(model.ContentFor(result), parseAndRecord: true);
            }
        }

        private void BtnClose_Click(object sender, RoutedEventArgs e)
        {
            ((App)Application.Current).RemoveOverlay(this);
        }

        protected override void OnClosed(EventArgs e)
        {
            _dismissTimer.Stop();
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
