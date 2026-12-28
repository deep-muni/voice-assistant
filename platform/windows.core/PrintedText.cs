namespace Jarvis.Desktop.Core;

/// <summary>The text in a picture. Some apps paint text that they tell nobody about.</summary>
internal static class PrintedText
{
    /// <summary>Text of an ordinary size is too small to be read well.</summary>
    private const int Larger = 2;

    /// <summary>Every row of text, with places counted from the top left of the picture.</summary>
    public static IEnumerable<TextPlace> In(int[] pixels, int width, int height, ILetterReader reader)
    {
        if (Math.Max(width, height) * Larger > reader.LongestSide)
        {
            throw new DesktopException("That window is too large to check a picture of it for secrets.");
        }
        return Rows(reader.Read(Enlarged(pixels, width, height), width * Larger, height * Larger)).Select(row => new TextPlace(
            string.Join(' ', row.Select(word => word.Text)), false,
            (int)row.Min(word => word.Left) / Larger, (int)row.Min(word => word.Top) / Larger,
            // What could not be read to the right of it belongs to the same row.
            width, ((int)row.Max(word => word.Bottom) / Larger) + 1));
    }

    /// <summary>The pieces of a row come apart, and in any order.</summary>
    private static IEnumerable<List<PrintedWord>> Rows(IEnumerable<PrintedWord> words)
    {
        var rows = new List<List<PrintedWord>>();
        foreach (var word in words.OrderBy(word => word.Middle))
        {
            var row = rows.LastOrDefault();
            if (row is null || word.Middle > row[^1].Bottom || word.Top > row[^1].Middle)
            {
                rows.Add(row = []);
            }
            row.Add(word);
        }
        return rows.Select(row => row.OrderBy(word => word.Left).ToList());
    }

    /// <summary>In between two pixels comes their average, because hard edges make letters harder to read.</summary>
    private static int[] Enlarged(int[] pixels, int width, int height)
    {
        var enlarged = new int[pixels.Length * Larger * Larger];
        for (var y = 0; y < height * Larger; y++)
        {
            for (var x = 0; x < width * Larger; x++)
            {
                int left = x / Larger, top = y / Larger, right = Math.Min(left + (x % Larger), width - 1), bottom = Math.Min(top + (y % Larger), height - 1);
                enlarged[(y * width * Larger) + x] = Average(Average(pixels[(top * width) + left], pixels[(top * width) + right]), Average(pixels[(bottom * width) + left], pixels[(bottom * width) + right]));
            }
        }
        return enlarged;
    }

    private static int Average(int one, int other) => (one & other) + (((one ^ other) & 0x00FEFEFE) >> 1);
}
