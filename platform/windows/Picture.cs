using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;

namespace Jarvis.Desktop;

/// <summary>What a part of the screen looks like for a moment. It never leaves the memory of this program.</summary>
internal sealed unsafe partial class Picture
{
    private const uint CopyPixels = 0x00CC0020;
    private const int BytesPerPixel = 4, OnlyColour = 0xFFFFFF;
    private readonly Area area;
    private readonly int[] pixels;

    private Picture(Area area)
    {
        this.area = area;
        pixels = new int[Width * Height];
    }

    private int Width => area.Right - area.Left;

    private int Height => area.Bottom - area.Top;

    public static Picture Of(Area area)
    {
        var picture = new Picture(area);
        var screen = GetDC(0);
        var copy = CreateCompatibleDC(screen);
        var format = new Format { Size = Unsafe.SizeOf<Format>(), Width = picture.Width, Height = -picture.Height, Planes = 1, BitsPerPixel = BytesPerPixel * 8 };
        var bitmap = CreateDIBSection(copy, in format, 0, out var bits, 0, 0);
        try
        {
            var before = SelectObject(copy, bitmap);
            var isCopied = BitBlt(copy, 0, 0, picture.Width, picture.Height, screen, area.Left, area.Top, CopyPixels);
            SelectObject(copy, before);
            if (bitmap == 0 || !isCopied)
            {
                throw new DesktopException("I could not check what was drawn.");
            }
            new ReadOnlySpan<int>(bits, picture.pixels.Length).CopyTo(picture.pixels);
            return picture;
        }
        finally
        {
            DeleteObject(bitmap);
            DeleteDC(copy);
            _ = ReleaseDC(0, screen);
        }
    }

    /// <summary>Whether anything right around this point of the screen looks different in the other picture of the same area.</summary>
    public bool DiffersAt(Point point, Picture other)
    {
        for (var y = Math.Max(area.Top, point.Y - 1); y <= Math.Min(area.Bottom - 1, point.Y + 1); y++)
        {
            for (var x = Math.Max(area.Left, point.X - 1); x <= Math.Min(area.Right - 1, point.X + 1); x++)
            {
                var at = ((y - area.Top) * Width) + x - area.Left;
                if (((pixels[at] ^ other.pixels[at]) & OnlyColour) != 0)
                {
                    return true;
                }
            }
        }
        return false;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct Format
    {
        public int Size, Width, Height;
        public short Planes, BitsPerPixel;
        public int Compression, ImageSize, AcrossPerMetre, DownPerMetre, ColoursUsed, ColoursNeeded;
    }

    [LibraryImport("user32.dll")]
    private static partial nint GetDC(nint window);
    [LibraryImport("user32.dll")]
    private static partial int ReleaseDC(nint window, nint context);
    [LibraryImport("gdi32.dll")]
    private static partial nint CreateCompatibleDC(nint context);
    [LibraryImport("gdi32.dll")]
    private static partial nint CreateDIBSection(nint context, in Format format, uint usage, out void* bits, nint section, uint offset);
    [LibraryImport("gdi32.dll")]
    private static partial nint SelectObject(nint context, nint made);
    [LibraryImport("gdi32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool DeleteObject(nint made);
    [LibraryImport("gdi32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool DeleteDC(nint context);
    [LibraryImport("gdi32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool BitBlt(nint to, int x, int y, int width, int height, nint from, int fromX, int fromY, uint how);
}
