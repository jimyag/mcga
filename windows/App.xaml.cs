using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Threading;
using MCGA.MCGACore;

namespace MCGA
{
    public partial class App : System.Windows.Application
    {
        public static string? StartupArgument { get; set; }

        public AppPreferences Preferences { get; private set; } = null!;
        public ClipboardModel Model { get; private set; } = null!;
        public VideoDownloadManager VideoDownloads { get; } = new VideoDownloadManager();
        public WindowsUpdateService Updates { get; } = new WindowsUpdateService();

        private TrayIconView? _trayIconView;
        private ClipboardPopoverWindow? _popoverWindow;
        private SettingsWindow? _settingsWindow;
        private VideoDownloadProgressWindow? _videoDownloadWindow;
        private readonly List<FloatingOverlayWindow> _activeOverlays = new List<FloatingOverlayWindow>();
        private GlobalHotkeyManager? _globalHotkey;
        private bool _repositioningOverlays;

        public App()
        {
            AppLogger.Initialize();
            AppLogger.Info("App constructor started");

            DispatcherUnhandledException += (sender, args) =>
            {
                AppLogger.Error("Dispatcher unhandled exception", args.Exception);
            };

            AppDomain.CurrentDomain.UnhandledException += (sender, args) =>
            {
                AppLogger.Error($"AppDomain unhandled exception. IsTerminating={args.IsTerminating}", args.ExceptionObject as Exception);
            };

            TaskScheduler.UnobservedTaskException += (sender, args) =>
            {
                AppLogger.Error("Unobserved task exception", args.Exception);
            };

            AppLogger.Info("App exception handlers registered");
        }

        protected override void OnStartup(StartupEventArgs e)
        {
            AppLogger.Info("OnStartup started");

            try
            {
                base.OnStartup(e);
                AppLogger.Info("Base OnStartup completed");

                ShutdownMode = ShutdownMode.OnExplicitShutdown;
                AppLogger.Info("ShutdownMode set to OnExplicitShutdown");

                Preferences = new AppPreferences();
                AppLogger.Info("Preferences loaded");
                HistoryStore.Shared.RetentionDays = Preferences.HistoryRetentionDays;

                Model = new ClipboardModel(Preferences);
                AppLogger.Info("Clipboard model created");

                _trayIconView = (TrayIconView)FindResource("TrayIconView");
                AppLogger.Info("Tray icon resource resolved");

                Model.OnNewResults = (content, results) =>
                {
                    AppLogger.Info($"New parser results received. ContentLength={content.Length}, ResultCount={results.Count}");
                    ShowFloatingOverlay(content, results);
                };

                Model.Start();
                VideoDownloads.StateChanged += UpdateVideoDownloadWindow;
                Updates.UpdateAvailableFound += version => _trayIconView?.ShowUpdateAvailable(version);
                _globalHotkey = new GlobalHotkeyManager(ShowPopover);
                UpdateGlobalHotkey();
                AppLogger.Info($"Application startup completed. LogPath={AppLogger.LogPath}");
                _ = Updates.CheckIfDueAsync(Preferences);

                if (StartupArgument == "--show-history")
                {
                    var timer = new DispatcherTimer(DispatcherPriority.Background)
                    {
                        Interval = TimeSpan.FromMilliseconds(800)
                    };
                    timer.Tick += (_, _) =>
                    {
                        timer.Stop();
                        ShowPopover();
                    };
                    timer.Start();
                }
                else if (StartupArgument == "--settings")
                {
                    Dispatcher.BeginInvoke(new Action(ShowSettings));
                }
            }
            catch (Exception ex)
            {
                AppLogger.Error("OnStartup failed", ex);
                throw;
            }
        }

        public void ShowPopover()
        {
            AppLogger.Info("ShowPopover requested");

            EnsurePopoverWindow();

            if (_popoverWindow!.IsVisible)
            {
                _popoverWindow.Hide();
            }
            else
            {
                Model.CapturePasteTarget();
                var workArea = SystemParameters.WorkArea;
                double width = Math.Min(1000, workArea.Width - 16);
                double height = Math.Min(680, workArea.Height - 16);
                _popoverWindow.Width = width;
                _popoverWindow.Height = height;
                _popoverWindow.Left = workArea.Right - width - 16;
                _popoverWindow.Top = workArea.Bottom - height - 16;
                _popoverWindow.Show();
                _popoverWindow.Activate();
                _popoverWindow.FocusSearch();
            }
        }

        private void EnsurePopoverWindow()
        {
            if (_popoverWindow != null)
            {
                return;
            }

            _popoverWindow = new ClipboardPopoverWindow(Model, Preferences);
            _popoverWindow.Closed += (s, e) => _popoverWindow = null;
            AppLogger.Info("Popover window created");
        }

        public void ShowSettings()
        {
            AppLogger.Info("ShowSettings requested");
            Model.ReloadParsersIfConfigChanged();

            if (_settingsWindow != null)
            {
                if (!_settingsWindow.IsVisible)
                {
                    _settingsWindow.Show();
                }
                if (_settingsWindow.WindowState == WindowState.Minimized)
                {
                    _settingsWindow.WindowState = WindowState.Normal;
                }
                _settingsWindow.Activate();
                return;
            }

            _settingsWindow = new SettingsWindow(Model, Preferences);
            _settingsWindow.Closed += (s, e) => _settingsWindow = null;
            _settingsWindow.WindowStartupLocation = WindowStartupLocation.CenterScreen;
            _settingsWindow.Show();
            _settingsWindow.Activate();
        }

        public void CloseSettings()
        {
            _settingsWindow?.CloseForExit();
        }

        public async void CheckForUpdates()
        {
            ShowSettings();
            await Updates.CheckAsync(Preferences, manual: true);
        }

        public void NotifyPreferenceChanged()
        {
            HistoryStore.Shared.RetentionDays = Preferences.HistoryRetentionDays;
            Model.RefreshHistory();
            UpdateGlobalHotkey();
            _popoverWindow?.UpdateThemeAndLanguage();
            _settingsWindow?.UpdateThemeAndLanguage();
            foreach (var overlay in _activeOverlays)
            {
                overlay.UpdateThemeAndLanguage();
            }
        }

        private void ShowFloatingOverlay(string content, List<ParseResult> results)
        {
            Dispatcher.Invoke(() =>
            {
                if (!Preferences.OverlayEnabled) return;
                results = results
                    .Where(result => Preferences.IsParserOverlayEnabled(result.ParserName))
                    .ToList();
                if (results.Count == 0) return;

                AppLogger.Info($"Showing floating overlay. ActiveOverlayCount={_activeOverlays.Count}, ResultCount={results.Count}");

                while (_activeOverlays.Count >= 4)
                {
                    var oldest = _activeOverlays[0];
                    _activeOverlays.RemoveAt(0);
                    oldest.Close();
                }

                var overlay = new FloatingOverlayWindow(content, results, Preferences);
                overlay.SizeChanged += (_, _) => RepositionOverlays();
                _activeOverlays.Add(overlay);

                overlay.Show();
                overlay.StartTimer();
                RepositionOverlays();
            });
        }

        private void UpdateGlobalHotkey()
        {
            _globalHotkey?.Update(Preferences.HistoryShortcutEnabled, Preferences.HistoryShortcut);
        }

        private void UpdateVideoDownloadWindow()
        {
            Dispatcher.Invoke(() =>
            {
                if (VideoDownloads.Phase == null)
                {
                    if (_videoDownloadWindow != null)
                    {
                        var window = _videoDownloadWindow;
                        _videoDownloadWindow = null;
                        window.Close();
                    }
                    RepositionOverlays();
                    return;
                }

                if (_videoDownloadWindow == null)
                {
                    _videoDownloadWindow = new VideoDownloadProgressWindow(VideoDownloads, Preferences);
                    _videoDownloadWindow.Closed += (_, _) => _videoDownloadWindow = null;
                }
                _videoDownloadWindow.UpdateAll();
                if (!_videoDownloadWindow.IsVisible)
                {
                    _videoDownloadWindow.Show();
                }
                RepositionOverlays();
            });
        }

        public void RemoveOverlay(FloatingOverlayWindow window)
        {
            Dispatcher.Invoke(() =>
            {
                AppLogger.Info($"Removing floating overlay. ActiveOverlayCount={_activeOverlays.Count}");

                if (_activeOverlays.Remove(window))
                {
                    window.Close();
                    RepositionOverlays();
                }
            });
        }

        public void RepositionOverlays()
        {
            if (_repositioningOverlays) return;
            if (!Dispatcher.CheckAccess())
            {
                Dispatcher.BeginInvoke(new Action(RepositionOverlays));
                return;
            }

            var workArea = SystemParameters.WorkArea;
            double width = Math.Min(520, workArea.Width - 32);
            double x = workArea.Right - width - 16;
            double y = workArea.Top + 16;
            const double gap = 12;

            if (_videoDownloadWindow?.IsVisible == true)
            {
                _videoDownloadWindow.Width = width;
                _videoDownloadWindow.Left = x;
                _videoDownloadWindow.Top = y;
                y += Math.Max(_videoDownloadWindow.ActualHeight, 100) + gap;
            }

            double availableHeight = workArea.Bottom - y - 16 - gap * Math.Max(0, _activeOverlays.Count - 1);
            double heightPerOverlay = _activeOverlays.Count == 0
                ? 0
                : availableHeight / _activeOverlays.Count;
            while (_activeOverlays.Count > 1 && heightPerOverlay < 180)
            {
                var oldest = _activeOverlays[0];
                _activeOverlays.RemoveAt(0);
                oldest.Close();
                availableHeight = workArea.Bottom - y - 16 - gap * Math.Max(0, _activeOverlays.Count - 1);
                heightPerOverlay = availableHeight / _activeOverlays.Count;
            }

            _repositioningOverlays = true;
            try
            {
                // The newest overlay is last in the list and belongs at the top.
                for (int i = _activeOverlays.Count - 1; i >= 0; i--)
                {
                    var overlay = _activeOverlays[i];
                    overlay.SetMaximumHeight(heightPerOverlay);
                    overlay.UpdateLayout();
                    overlay.Width = width;
                    overlay.Left = x;
                    overlay.Top = y;
                    double height = overlay.ActualHeight > 0 ? overlay.ActualHeight : 120;
                    y += height + gap;
                }
            }
            finally
            {
                _repositioningOverlays = false;
            }
        }

        protected override void OnExit(ExitEventArgs e)
        {
            AppLogger.Info($"OnExit started. ApplicationExitCode={e.ApplicationExitCode}");
            VideoDownloads.Cancel();
            CloseSettings();
            _trayIconView?.Dispose();
            _globalHotkey?.Dispose();
            AppLogger.Info("Tray icon disposed");
            base.OnExit(e);
            AppLogger.Info("OnExit completed");
        }
    }
}
