using System.Runtime.InteropServices;
using System.Runtime.InteropServices.WindowsRuntime;
using Windows.Foundation;
using Windows.Graphics.Imaging;
using Windows.Media.Ocr;

namespace Jarvis.Desktop;

/// <summary>Reads the text in a picture with what Windows has for it, on this computer. Some apps paint text that they tell nobody about.</summary>
internal static class PrintedText
{
    /// <summary>Text of an ordinary size is too small for Windows to read well.</summary>
    private const int Larger = 2;

    /// <summary>Every row of text, with places counted from the top left of the picture.</summary>
    public static IEnumerable<TextPlace> In(int[] pixels, int width, int height)
    {
        var reader = OcrEngine.TryCreateFromUserProfileLanguages() ?? throw new DesktopException("Windows can't read text in pictures here, so a picture can't be checked for secrets.");
        if (Math.Max(width, height) * Larger > OcrEngine.MaxImageDimension)
        {
            throw new DesktopException("That window is too large to check a picture of it for secrets.");
        }
        var enlarged = MemoryMarshal.AsBytes<int>(Enlarged(pixels, width, height)).ToArray();
        using var picture = SoftwareBitmap.CreateCopyFromBuffer(enlarged.AsBuffer(), BitmapPixelFormat.Bgra8, width * Larger, height * Larger, BitmapAlphaMode.Ignore);
        var words = reader.RecognizeAsync(picture).AsTask().GetAwaiter().GetResult().Lines.SelectMany(line => line.Words);
        return Rows(words).Select(row => new TextPlace(string.Join(' ', row.Select(word => word.Text)), false,
            (int)row.Min(word => word.BoundingRect.Left) / Larger, (int)row.Min(word => word.BoundingRect.Top) / Larger,
            // What Windows could not read to the right of it belongs to the same row.
            width, ((int)row.Max(word => word.BoundingRect.Bottom) / Larger) + 1));
    }

    /// <summary>Windows returns the pieces of a row apart, and in any order.</summary>
    private static IEnumerable<List<OcrWord>> Rows(IEnumerable<OcrWord> words)
    {
        var rows = new List<List<OcrWord>>();
        foreach (var word in words.OrderBy(word => Middle(word.BoundingRect)))
        {
            var row = rows.LastOrDefault();
            if (row is null || Middle(word.BoundingRect) > row[^1].BoundingRect.Bottom || word.BoundingRect.Top > Middle(row[^1].BoundingRect))
            {
                rows.Add(row = []);
            }
            row.Add(word);
        }
        return rows.Select(row => row.OrderBy(word => word.BoundingRect.Left).ToList());
    }

    private static double Middle(Rect place) => (place.Top + place.Bottom) / 2;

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
