using System;
using System.Collections.Generic;

namespace MCGA.MCGACore
{
    public enum ParserCategory
    {
        Custom,
        Generator,
        Identifier,
        Network,
        Time,
        DataFormat,
        Text
    }

    public class ParseResult
    {
        public Guid Id { get; set; }
        public string ParserName { get; set; }
        public string Original { get; set; }
        public string Parsed { get; set; }
        public string? Details { get; set; }
        public bool IsVideoDownload => ParserName == "Video Download";

        public ParseResult(string parserName, string original, string parsed, string? details = null, Guid? id = null)
        {
            Id = id ?? Guid.NewGuid();
            ParserName = parserName;
            Original = original;
            Parsed = parsed;
            Details = details;
        }
    }

    public class ParserInfo
    {
        public string Id => Name;
        public string Name { get; set; }
        public string ZhDescription { get; set; }
        public string EnDescription { get; set; }
        public List<ParserExample> Examples { get; set; }
        public ParserCategory Category { get; set; } = ParserCategory.Text;

        public ParserInfo(
            string name,
            string zhDescription,
            string enDescription,
            List<ParserExample> examples,
            ParserCategory category = ParserCategory.Text)
        {
            Name = name;
            ZhDescription = zhDescription;
            EnDescription = enDescription;
            Examples = examples;
            Category = category;
        }
    }

    public class ParserExample
    {
        public string Id => Input;
        public string Input { get; set; }
        public string ZhExpected { get; set; }
        public string EnExpected { get; set; }

        public ParserExample(string input, string zhExpected, string enExpected)
        {
            Input = input;
            ZhExpected = zhExpected;
            EnExpected = enExpected;
        }
    }

    public static class ParserCategoryExtensions
    {
        public static bool ShowsFields(this ParserCategory category)
        {
            return category is ParserCategory.Custom
                or ParserCategory.Identifier
                or ParserCategory.Network
                or ParserCategory.Time;
        }

        public static string Content(this ParserCategory category, string parsed, string? details)
        {
            return category is ParserCategory.Custom or ParserCategory.DataFormat
                ? details ?? parsed
                : parsed;
        }
    }
}
