using System;
using System.IO;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Windows;
using MCGA;

internal static class Program
{
    [STAThread]
    private static void Main()
    {
        // Run in an isolated Windows session: these checks replace its clipboard.
        var model = new ClipboardModel(new AppPreferences());
        var poll = typeof(ClipboardModel).GetMethod("PollClipboard", BindingFlags.Instance | BindingFlags.NonPublic)!;
        var sequence = typeof(ClipboardModel).GetField("_lastSequence", BindingFlags.Instance | BindingFlags.NonPublic)!;

        foreach (bool failDuringQuery in new[] { false, true })
        {
            var broken = new BrokenClipboard(failDuringQuery);
            Clipboard.SetDataObject(broken, false);
            uint failedSequence = GetClipboardSequenceNumber();
            sequence.SetValue(model, unchecked(failedSequence - 1));
            poll.Invoke(model, null);
            if (!broken.FailureTriggered)
                throw new Exception("The broken clipboard provider was not read.");
            if (!failDuringQuery && !File.ReadAllText(AppLogger.LogPath).Contains($"Clipboard read failed; skipping sequence {failedSequence}"))
                throw new Exception("The clipboard read exception did not reach the recovery handler.");
            if (model.CurrentContent.Length != 0)
                throw new Exception("A failed clipboard read changed the current content.");

            // Matching current content avoids parsing or writing personal history.
            const string recovered = "clipboard recovered";
            model.CurrentContent = recovered;
            Clipboard.SetText(recovered);
            sequence.SetValue(model, unchecked(GetClipboardSequenceNumber() - 1));
            poll.Invoke(model, null);
            if ((uint)sequence.GetValue(model)! != GetClipboardSequenceNumber())
                throw new Exception("Polling did not consume the next clipboard change.");
            Console.WriteLine($"PASS: clipboard {(failDuringQuery ? "format query" : "data read")} failure and next poll");
            model.CurrentContent = "";
        }
        Clipboard.Clear();
    }

    [DllImport("user32.dll")]
    private static extern uint GetClipboardSequenceNumber();

    private sealed class BrokenClipboard : IDataObject
    {
        private readonly bool _failDuringQuery;
        public bool FailureTriggered { get; private set; }

        public BrokenClipboard(bool failDuringQuery) => _failDuringQuery = failDuringQuery;

        private void Fail()
        {
            FailureTriggered = true;
            throw new COMException("Invalid clipboard data", unchecked((int)0x800401D3));
        }

        public object GetData(string format, bool autoConvert)
        {
            if (format == DataFormats.UnicodeText) Fail();
            return null!;
        }
        public bool GetDataPresent(string format, bool autoConvert)
        {
            if (format != DataFormats.UnicodeText) return false;
            if (_failDuringQuery) Fail();
            return true;
        }
        public string[] GetFormats(bool autoConvert) => new[] { DataFormats.UnicodeText };
        public object GetData(string format) => GetData(format, true);
        public object GetData(Type format) => GetData(format.FullName!, true);
        public bool GetDataPresent(string format) => GetDataPresent(format, true);
        public bool GetDataPresent(Type format) => GetDataPresent(format.FullName!, true);
        public string[] GetFormats() => GetFormats(true);
        public void SetData(string format, object data, bool autoConvert) => throw new NotSupportedException();
        public void SetData(string format, object data) => throw new NotSupportedException();
        public void SetData(Type format, object data) => throw new NotSupportedException();
        public void SetData(object data) => throw new NotSupportedException();
    }
}
