using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Security.Cryptography;
using System.Text.Json;
using System.Text.Json.Serialization;
using System.Threading;
using System.Threading.Tasks;

namespace MCGA.MCGACore
{
    public enum HistoryContentKind
    {
        Text,
        Image,
        File
    }

    public enum HistoryPreviewKind
    {
        None,
        Text,
        Image
    }

    public class HistoryAttachment
    {
        public HistoryPreviewKind PreviewKind { get; set; }
        public string? AssetPath { get; set; }
        public string? OriginalAssetPath { get; set; }
        public string? FilePath { get; set; }
        public string? FileName { get; set; }
        public string? FileType { get; set; }
        public long? FileSize { get; set; }
        public int? ImageWidth { get; set; }
        public int? ImageHeight { get; set; }
        public string? TextPreview { get; set; }
    }

    public class HistoryEntry
    {
        public ulong Id { get; set; }
        public DateTime Timestamp { get; set; }
        public HistoryContentKind? ContentKind { get; set; } = HistoryContentKind.Text;
        public string? OriginalContent { get; set; }
        public bool? OriginalContentTruncated { get; set; }
        public string OriginalPreview { get; set; } = "";
        public List<HistoryResult> Results { get; set; } = new List<HistoryResult>();
        public HistoryAttachment? Attachment { get; set; }
        public bool? Pinned { get; set; }

        [JsonIgnore]
        public bool IsPinned => Pinned == true;

        [JsonIgnore]
        public HistoryContentKind Kind => ContentKind ?? HistoryContentKind.Text;
    }

    public class HistoryResult
    {
        public string ParserName { get; set; } = "";
        public string Parsed { get; set; } = "";
        public string? Details { get; set; }

        [JsonIgnore]
        public bool IsVideoDownload => ParserName == "Video Download";

        public HistoryResult()
        {
        }

        public HistoryResult(string parserName, string parsed, string? details = null)
        {
            ParserName = parserName;
            Parsed = parsed;
            Details = details;
        }
    }

    public class HistoryStore
    {
        public static HistoryStore Shared { get; } = new HistoryStore();

        public const int MaximumOriginalBytes = 256 * 1024;
        private const int MaximumUnpinnedEntries = 500;
        private const int PreviewLength = 200;

        private readonly string _filePath;
        private readonly SemaphoreSlim _semaphore = new SemaphoreSlim(1, 1);
        private readonly JsonSerializerOptions _jsonOptions;

        public string AssetsDirectory { get; }
        public int RetentionDays { get; set; }

        public HistoryStore()
        {
            string userProfile = Environment.GetFolderPath(Environment.SpecialFolder.UserProfile);
            string directory = Path.Combine(userProfile, ".local", "share", "mcga");
            _filePath = Path.Combine(directory, "history.json");
            AssetsDirectory = Path.Combine(directory, "history-assets");
            _jsonOptions = new JsonSerializerOptions
            {
                PropertyNamingPolicy = JsonNamingPolicy.CamelCase,
                WriteIndented = true
            };
            _jsonOptions.Converters.Add(new JsonStringEnumConverter());
        }

        public async Task<ulong> AppendTextAsync(string original, List<ParseResult> results)
        {
            await _semaphore.WaitAsync();
            try
            {
                var entries = await LoadAllInternalAsync();
                RepairDuplicateIDs(entries);

                bool truncated = System.Text.Encoding.UTF8.GetByteCount(original) > MaximumOriginalBytes;
                var existing = truncated
                    ? null
                    : entries.FirstOrDefault(entry => entry.Kind == HistoryContentKind.Text && entry.OriginalContent == original);

                HistoryEntry entry;
                if (existing != null)
                {
                    entries.Remove(existing);
                    existing.Timestamp = DateTime.Now;
                    existing.Results = ToHistoryResults(results);
                    entry = existing;
                }
                else
                {
                    entry = new HistoryEntry
                    {
                        Id = NextID(entries),
                        Timestamp = DateTime.Now,
                        ContentKind = HistoryContentKind.Text,
                        OriginalContent = truncated ? null : original,
                        OriginalContentTruncated = truncated ? true : null,
                        OriginalPreview = MakePreview(original),
                        Results = ToHistoryResults(results)
                    };
                }

                entries.Add(entry);
                await SaveInternalAsync(entries);
                return entry.Id;
            }
            finally
            {
                _semaphore.Release();
            }
        }

        public async Task AppendAttachmentAsync(HistoryContentKind kind, string originalPreview, HistoryAttachment attachment)
        {
            await _semaphore.WaitAsync();
            try
            {
                var entries = await LoadAllInternalAsync();
                RepairDuplicateIDs(entries);

                var latest = entries.LastOrDefault();
                if (latest != null && latest.Kind == kind && HasSameAsset(latest.Attachment, attachment))
                {
                    RemoveAttachmentFiles(attachment);
                    return;
                }

                entries.Add(new HistoryEntry
                {
                    Id = NextID(entries),
                    Timestamp = DateTime.Now,
                    ContentKind = kind,
                    OriginalPreview = originalPreview,
                    Results = new List<HistoryResult>(),
                    Attachment = attachment
                });
                await SaveInternalAsync(entries);
            }
            finally
            {
                _semaphore.Release();
            }
        }

        public async Task SetResultsAsync(ulong id, List<ParseResult> results)
        {
            await _semaphore.WaitAsync();
            try
            {
                var entries = await LoadAllInternalAsync();
                var entry = entries.FirstOrDefault(item => item.Id == id);
                if (entry == null) return;
                entry.Results = ToHistoryResults(results);
                await SaveInternalAsync(entries);
            }
            finally
            {
                _semaphore.Release();
            }
        }

        public async Task PromoteAsync(ulong id)
        {
            await _semaphore.WaitAsync();
            try
            {
                var entries = await LoadAllInternalAsync();
                RepairDuplicateIDs(entries);
                var entry = entries.FirstOrDefault(item => item.Id == id);
                if (entry == null) return;
                entries.Remove(entry);
                entry.Timestamp = DateTime.Now;
                entries.Add(entry);
                await SaveInternalAsync(entries);
            }
            finally
            {
                _semaphore.Release();
            }
        }

        public async Task SetPinnedAsync(ulong id, bool pinned)
        {
            await _semaphore.WaitAsync();
            try
            {
                var entries = await LoadAllInternalAsync();
                var entry = entries.FirstOrDefault(item => item.Id == id);
                if (entry == null) return;
                entry.Pinned = pinned ? true : null;
                await SaveInternalAsync(entries);
            }
            finally
            {
                _semaphore.Release();
            }
        }

        public async Task DeleteAsync(ulong id)
        {
            await _semaphore.WaitAsync();
            try
            {
                var entries = await LoadAllInternalAsync();
                var removed = entries.Where(entry => entry.Id == id).ToList();
                entries.RemoveAll(entry => entry.Id == id);
                await SaveInternalAsync(entries);
                foreach (var entry in removed)
                {
                    RemoveAttachmentFiles(entry.Attachment);
                }
            }
            finally
            {
                _semaphore.Release();
            }
        }

        public async Task<List<HistoryEntry>> LoadAllAsync()
        {
            await _semaphore.WaitAsync();
            try
            {
                return await LoadAllInternalAsync();
            }
            finally
            {
                _semaphore.Release();
            }
        }

        public async Task<List<HistoryEntry>> GetAllRecentAsync()
        {
            var entries = await LoadAllAsync();
            if (RetentionDays > 0)
            {
                DateTime cutoff = DateTime.Now.AddDays(-RetentionDays);
                var expired = entries.Where(entry => !entry.IsPinned && entry.Timestamp < cutoff).ToList();
                if (expired.Count > 0)
                {
                    entries.RemoveAll(entry => expired.Contains(entry));
                    await _semaphore.WaitAsync();
                    try
                    {
                        await SaveInternalAsync(entries);
                    }
                    finally
                    {
                        _semaphore.Release();
                    }
                    foreach (var entry in expired)
                    {
                        RemoveAttachmentFiles(entry.Attachment);
                    }
                }
            }
            var newestFirst = entries.OrderByDescending(entry => entry.Timestamp).ToList();
            return newestFirst.Where(entry => entry.IsPinned)
                .Concat(newestFirst.Where(entry => !entry.IsPinned))
                .ToList();
        }

        public async Task<List<HistoryEntry>> GetRecentAsync(int count)
        {
            var entries = await GetAllRecentAsync();
            return entries.Take(count).ToList();
        }

        public async Task ClearAsync()
        {
            await _semaphore.WaitAsync();
            try
            {
                var entries = await LoadAllInternalAsync();
                var pinned = entries.Where(entry => entry.IsPinned).ToList();
                await SaveInternalAsync(pinned);

                var referenced = pinned
                    .SelectMany(entry => AssetPaths(entry.Attachment))
                    .Select(Path.GetFileName)
                    .Where(name => !string.IsNullOrEmpty(name))
                    .ToHashSet(StringComparer.OrdinalIgnoreCase);
                if (Directory.Exists(AssetsDirectory))
                {
                    foreach (string file in Directory.EnumerateFiles(AssetsDirectory))
                    {
                        if (!referenced.Contains(Path.GetFileName(file)))
                        {
                            TryDelete(file);
                        }
                    }
                }
            }
            finally
            {
                _semaphore.Release();
            }
        }

        private async Task<List<HistoryEntry>> LoadAllInternalAsync()
        {
            if (!File.Exists(_filePath)) return new List<HistoryEntry>();
            try
            {
                await using var stream = File.OpenRead(_filePath);
                var list = await JsonSerializer.DeserializeAsync<List<HistoryEntry>>(stream, _jsonOptions);
                var entries = list ?? new List<HistoryEntry>();
                foreach (var entry in entries)
                {
                    entry.Results ??= new List<HistoryResult>();
                }
                return entries;
            }
            catch
            {
                return new List<HistoryEntry>();
            }
        }

        private async Task SaveInternalAsync(List<HistoryEntry> entries)
        {
            var dropped = new List<HistoryEntry>();
            int unpinnedCount = entries.Count(entry => !entry.IsPinned);
            int excess = unpinnedCount - MaximumUnpinnedEntries;
            if (excess > 0)
            {
                var droppedIds = entries
                    .Where(entry => !entry.IsPinned)
                    .OrderBy(entry => entry.Timestamp)
                    .Take(excess)
                    .Select(entry => entry.Id)
                    .ToHashSet();
                dropped.AddRange(entries.Where(entry => droppedIds.Contains(entry.Id)));
                entries.RemoveAll(entry => droppedIds.Contains(entry.Id));
            }

            string directory = Path.GetDirectoryName(_filePath)!;
            Directory.CreateDirectory(directory);
            string tempFile = _filePath + ".tmp";
            await using (var stream = File.Create(tempFile))
            {
                await JsonSerializer.SerializeAsync(stream, entries, _jsonOptions);
            }
            File.Move(tempFile, _filePath, true);

            foreach (var entry in dropped)
            {
                RemoveAttachmentFiles(entry.Attachment);
            }
        }

        private static List<HistoryResult> ToHistoryResults(IEnumerable<ParseResult> results)
        {
            return results
                .Select(result => new HistoryResult(result.ParserName, result.Parsed, result.Details))
                .ToList();
        }

        private static string MakePreview(string value)
        {
            if (value.Length <= PreviewLength) return value;
            int length = PreviewLength;
            if (char.IsHighSurrogate(value[length - 1]))
            {
                length--;
            }
            return value.Substring(0, length) + "...";
        }

        private static ulong NextID(IEnumerable<HistoryEntry> entries)
        {
            return (entries.Select(entry => entry.Id).DefaultIfEmpty(0UL).Max()) + 1;
        }

        private static void RepairDuplicateIDs(List<HistoryEntry> entries)
        {
            var seen = new HashSet<ulong>();
            ulong next = NextID(entries);
            foreach (var entry in entries)
            {
                if (seen.Add(entry.Id)) continue;
                entry.Id = next++;
                seen.Add(entry.Id);
            }
        }

        private static bool HasSameAsset(HistoryAttachment? stored, HistoryAttachment added)
        {
            if (stored == null
                || stored.FilePath != added.FilePath
                || string.IsNullOrEmpty(stored.AssetPath)
                || string.IsNullOrEmpty(added.AssetPath)
                || !File.Exists(stored.AssetPath)
                || !File.Exists(added.AssetPath))
            {
                return false;
            }

            try
            {
                return SHA256.HashData(File.ReadAllBytes(stored.AssetPath))
                    .SequenceEqual(SHA256.HashData(File.ReadAllBytes(added.AssetPath)));
            }
            catch
            {
                return false;
            }
        }

        private static IEnumerable<string> AssetPaths(HistoryAttachment? attachment)
        {
            if (attachment == null) yield break;
            if (!string.IsNullOrEmpty(attachment.AssetPath)) yield return attachment.AssetPath;
            if (!string.IsNullOrEmpty(attachment.OriginalAssetPath)) yield return attachment.OriginalAssetPath;
        }

        private static void RemoveAttachmentFiles(HistoryAttachment? attachment)
        {
            foreach (string path in AssetPaths(attachment))
            {
                TryDelete(path);
            }
        }

        private static void TryDelete(string path)
        {
            try
            {
                if (File.Exists(path))
                {
                    File.Delete(path);
                }
            }
            catch
            {
                // History is best-effort, just like the entry itself.
            }
        }
    }
}
