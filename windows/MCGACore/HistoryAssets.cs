using System;
using System.Collections.Generic;
using System.IO;
using System.Text;
using System.Windows.Media;
using System.Windows.Media.Imaging;

namespace MCGA.MCGACore
{
    public static class HistoryAssets
    {
        private const int PreviewMaxPixels = 900;
        private const int TextPreviewLimit = 256 * 1024;

        private static readonly HashSet<string> ImageExtensions = new HashSet<string>(StringComparer.OrdinalIgnoreCase)
        {
            ".png", ".jpg", ".jpeg", ".gif", ".bmp", ".webp", ".tif", ".tiff", ".ico", ".heic"
        };

        private static readonly HashSet<string> TextExtensions = new HashSet<string>(StringComparer.OrdinalIgnoreCase)
        {
            ".txt", ".md", ".json", ".json5", ".xml", ".yaml", ".yml", ".toml", ".csv",
            ".log", ".ini", ".cfg", ".conf", ".cs", ".xaml", ".swift", ".js", ".ts", ".py",
            ".go", ".java", ".kt", ".rs", ".sh", ".ps1", ".html", ".htm", ".css"
        };

        public sealed class SavedImage
        {
            public string PreviewPath { get; init; } = "";
            public string OriginalPath { get; init; } = "";
            public int PixelWidth { get; init; }
            public int PixelHeight { get; init; }
        }

        public static SavedImage? SaveClipboardImage(byte[]? originalBytes, BitmapSource bitmap, string directory)
        {
            try
            {
                Directory.CreateDirectory(directory);
                string name = Guid.NewGuid().ToString("N");
                string originalPath = Path.Combine(directory, name + "-original.png");
                string previewPath = Path.Combine(directory, name + ".png");

                BitmapSource original = originalBytes != null && originalBytes.Length > 0
                    ? Decode(originalBytes) ?? bitmap
                    : bitmap;
                original.Freeze();

                if (!SavePng(original, originalPath) || !SavePreview(original, previewPath))
                {
                    TryDelete(originalPath);
                    TryDelete(previewPath);
                    return null;
                }

                return new SavedImage
                {
                    PreviewPath = previewPath,
                    OriginalPath = originalPath,
                    PixelWidth = original.PixelWidth,
                    PixelHeight = original.PixelHeight
                };
            }
            catch
            {
                return null;
            }
        }

        public static HistoryAttachment DescribeFile(string path, string directory)
        {
            var info = new FileInfo(path);
            string extension = info.Extension;
            string type = extension.Length > 1
                ? extension.TrimStart('.').ToUpperInvariant()
                : "File";
            var attachment = new HistoryAttachment
            {
                PreviewKind = HistoryPreviewKind.None,
                FilePath = path,
                FileName = info.Name,
                FileType = type,
                FileSize = info.Exists ? info.Length : null
            };

            if (info.Exists && ImageExtensions.Contains(extension))
            {
                var preview = SaveFilePreview(path, directory);
                if (preview != null)
                {
                    attachment.PreviewKind = HistoryPreviewKind.Image;
                    attachment.AssetPath = preview.PreviewPath;
                    attachment.ImageWidth = preview.PixelWidth;
                    attachment.ImageHeight = preview.PixelHeight;
                }
                return attachment;
            }

            if (info.Exists && TextExtensions.Contains(extension))
            {
                string? text = ReadTextPreview(path);
                if (!string.IsNullOrEmpty(text))
                {
                    attachment.PreviewKind = HistoryPreviewKind.Text;
                    attachment.TextPreview = text;
                }
            }

            return attachment;
        }

        private static SavedImage? SaveFilePreview(string path, string directory)
        {
            try
            {
                var bitmap = DecodeFile(path);
                if (bitmap == null) return null;
                Directory.CreateDirectory(directory);
                string previewPath = Path.Combine(directory, Guid.NewGuid().ToString("N") + ".png");
                if (!SavePreview(bitmap, previewPath))
                {
                    TryDelete(previewPath);
                    return null;
                }
                return new SavedImage
                {
                    PreviewPath = previewPath,
                    PixelWidth = bitmap.PixelWidth,
                    PixelHeight = bitmap.PixelHeight
                };
            }
            catch
            {
                return null;
            }
        }

        private static BitmapSource? DecodeFile(string path)
        {
            using var stream = File.OpenRead(path);
            var frame = BitmapFrame.Create(stream, BitmapCreateOptions.PreservePixelFormat, BitmapCacheOption.OnLoad);
            frame.Freeze();
            return frame;
        }

        private static BitmapSource? Decode(byte[] data)
        {
            using var stream = new MemoryStream(data);
            var frame = BitmapFrame.Create(stream, BitmapCreateOptions.PreservePixelFormat, BitmapCacheOption.OnLoad);
            frame.Freeze();
            return frame;
        }

        private static bool SavePreview(BitmapSource source, string path)
        {
            double scale = Math.Min(
                1,
                Math.Min(
                    (double)PreviewMaxPixels / source.PixelWidth,
                    (double)PreviewMaxPixels / source.PixelHeight));
            BitmapSource preview = source;
            if (scale < 1)
            {
                var transformed = new TransformedBitmap(source, new ScaleTransform(scale, scale));
                transformed.Freeze();
                preview = transformed;
            }
            return SavePng(preview, path);
        }

        private static bool SavePng(BitmapSource source, string path)
        {
            try
            {
                var encoder = new PngBitmapEncoder();
                encoder.Frames.Add(BitmapFrame.Create(source));
                using var stream = File.Create(path);
                encoder.Save(stream);
                return true;
            }
            catch
            {
                return false;
            }
        }

        private static string? ReadTextPreview(string path)
        {
            try
            {
                using var stream = File.OpenRead(path);
                using var reader = new StreamReader(
                    stream,
                    Encoding.UTF8,
                    detectEncodingFromByteOrderMarks: true,
                    bufferSize: 4096,
                    leaveOpen: false);
                var buffer = new char[TextPreviewLimit];
                int count = reader.ReadBlock(buffer, 0, buffer.Length);
                return count > 0 ? new string(buffer, 0, count) : null;
            }
            catch
            {
                return null;
            }
        }

        private static void TryDelete(string path)
        {
            try
            {
                if (File.Exists(path)) File.Delete(path);
            }
            catch
            {
                // An unused preview is harmless.
            }
        }
    }
}
