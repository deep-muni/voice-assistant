using System.Runtime.InteropServices;
using System.Runtime.InteropServices.WindowsRuntime;
using Jarvis.Desktop.Core;
using Windows.Graphics.Imaging;
using Windows.Media.Ocr;

namespace Jarvis.Desktop.Native;

/// <summary>Reads the text in a picture with what Windows has for it, on this computer.</summary>
internal sealed class LetterReader : ILetterReader
{
    public int LongestSide => (int)OcrEngine.MaxImageDimension;

    public IReadOnlyList<PrintedWord> Read(int[] pixels, int width, int height)
    {
        var reader = OcrEngine.TryCreateFromUserProfileLanguages() ?? throw new DesktopException("Windows can't read text in pictures here, so a picture can't be checked for secrets.");
        using var picture = SoftwareBitmap.CreateCopyFromBuffer(MemoryMarshal.AsBytes<int>(pixels).ToArray().AsBuffer(), BitmapPixelFormat.Bgra8, width, height, BitmapAlphaMode.Ignore);
        var lines = reader.RecognizeAsync(picture).AsTask().GetAwaiter().GetResult().Lines;
        return [.. lines.SelectMany(line => line.Words).Select(word => new PrintedWord(word.Text, word.BoundingRect.Left, word.BoundingRect.Top, word.BoundingRect.Right, word.BoundingRect.Bottom))];
    }
}
