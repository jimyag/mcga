using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Windows.Input;
using System.Windows.Interop;

namespace MCGA
{
    public sealed class GlobalHotkeyManager : IDisposable
    {
        private const int HotkeyId = 0x4D43;
        private const int WmHotkey = 0x0312;
        private const uint ModAlt = 0x0001;
        private const uint ModControl = 0x0002;
        private const uint ModShift = 0x0004;
        private const uint ModWin = 0x0008;

        private readonly Action _onPressed;
        private HwndSource? _source;
        private bool _registered;

        [DllImport("user32.dll")]
        [return: MarshalAs(UnmanagedType.Bool)]
        private static extern bool RegisterHotKey(IntPtr hWnd, int id, uint modifiers, uint virtualKey);

        [DllImport("user32.dll")]
        [return: MarshalAs(UnmanagedType.Bool)]
        private static extern bool UnregisterHotKey(IntPtr hWnd, int id);

        public GlobalHotkeyManager(Action onPressed)
        {
            _onPressed = onPressed;
            var parameters = new HwndSourceParameters("MCGA.GlobalHotkey")
            {
                Width = 0,
                Height = 0,
                WindowStyle = 0
            };
            _source = new HwndSource(parameters);
            _source.AddHook(WndProc);
        }

        public void Update(bool enabled, string shortcut)
        {
            Unregister();
            if (!enabled) return;
            if (!TryParse(shortcut, out uint modifiers, out uint key))
            {
                AppLogger.Error($"Invalid history shortcut: {shortcut}");
                return;
            }

            _registered = RegisterHotKey(_source!.Handle, HotkeyId, modifiers, key);
            if (!_registered)
            {
                AppLogger.Error($"Failed to register history shortcut: {shortcut}");
            }
        }

        private IntPtr WndProc(IntPtr hwnd, int msg, IntPtr wParam, IntPtr lParam, ref bool handled)
        {
            if (msg == WmHotkey && wParam.ToInt32() == HotkeyId)
            {
                handled = true;
                _onPressed();
            }
            return IntPtr.Zero;
        }

        private void Unregister()
        {
            if (!_registered || _source == null) return;
            UnregisterHotKey(_source.Handle, HotkeyId);
            _registered = false;
        }

        private static bool TryParse(string shortcut, out uint modifiers, out uint virtualKey)
        {
            modifiers = 0;
            virtualKey = 0;
            var parts = shortcut.Split('+', StringSplitOptions.RemoveEmptyEntries | StringSplitOptions.TrimEntries);
            if (parts.Length < 2) return false;

            foreach (string part in parts[..^1])
            {
                switch (part.ToLowerInvariant())
                {
                    case "ctrl":
                    case "control":
                        modifiers |= ModControl;
                        break;
                    case "alt":
                        modifiers |= ModAlt;
                        break;
                    case "shift":
                        modifiers |= ModShift;
                        break;
                    case "win":
                    case "windows":
                        modifiers |= ModWin;
                        break;
                    default:
                        return false;
                }
            }
            if (modifiers == 0) return false;

            Key key = parts[^1].ToUpperInvariant() switch
            {
                "`" => Key.Oem3,
                "-" => Key.OemMinus,
                "=" => Key.OemPlus,
                "[" => Key.OemOpenBrackets,
                "]" => Key.Oem6,
                "\\" => Key.Oem5,
                ";" => Key.Oem1,
                "'" => Key.OemQuotes,
                "," => Key.OemComma,
                "." => Key.OemPeriod,
                "/" => Key.OemQuestion,
                var value when value.Length == 1 && value[0] >= 'A' && value[0] <= 'Z'
                    => Enum.Parse<Key>(value),
                var value when value.Length == 1 && value[0] >= '0' && value[0] <= '9'
                    => Enum.Parse<Key>("D" + value),
                var value => Enum.TryParse(value, true, out Key parsed) ? parsed : Key.None
            };
            if (key == Key.None) return false;
            virtualKey = (uint)KeyInterop.VirtualKeyFromKey(key);
            return virtualKey != 0;
        }

        public void Dispose()
        {
            Unregister();
            _source?.RemoveHook(WndProc);
            _source?.Dispose();
            _source = null;
        }
    }
}
