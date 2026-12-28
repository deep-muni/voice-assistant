using System.IO.Compression;
using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;

namespace Jarvis.Desktop;

/// <summary>What a part of the screen looks like for a moment. It is never kept.</summary>
internal sealed unsafe partial class Picture
{
    private const uint CopyPixels = 0x00CC0020, WithItsContent = 2;
    private const int BytesPerPixel = 4, OnlyColour = 0xFFFFFF, Colours = 3, LongestSide = 1280, Margin = 3;
    private readonly Area area;
    private readonly int[] pixels;

    private Picture(Area area)
    {
        this.area = area;
        pixels = new int[Width * Height];
    }

    private int Width => area.Right - area.Left;

    private int Height => area.Bottom - area.Top;

    public static Picture Of(Area area) => Taken(area, (screen, copy) => BitBlt(copy, 0, 0, area.Right - area.Left, area.Bottom - area.Top, screen, area.Left, area.Top, CopyPixels));

    /// <summary>Only this window, even where another one covers it.</summary>
    public static Picture Of(nint window) => Taken(OpenWindows.Size(window), (_, copy) => PrintWindow(window, copy, WithItsContent));

    private static Picture Taken(Area area, Func<nint, nint, bool> take)
    {
        var picture = new Picture(area);
        var screen = GetDC(0);
        var copy = CreateCompatibleDC(screen);
        var format = new Format { Size = Unsafe.SizeOf<Format>(), Width = picture.Width, Height = -picture.Height, Planes = 1, BitsPerPixel = BytesPerPixel * 8 };
        var bitmap = CreateDIBSection(copy, in format, 0, out var bits, 0, 0);
        try
        {
            var before = SelectObject(copy, bitmap);
            var isTaken = take(screen, copy);
            GdiFlush();
            SelectObject(copy, before);
            if (bitmap == 0 || !isTaken)
            {
                throw new DesktopException("I could not take a picture of it.");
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

    /// <summary>Small enough to send, with the texts that may have to be hidden first: those the app tells about and those that are only painted.</summary>
    public PictureInfo Shrunk(IEnumerable<TextPlace> told)
    {
        var printed = PrintedText.In(pixels, Width, Height).Select(text => text with { Left = text.Left + area.Left, Top = text.Top + area.Top, Right = text.Right + area.Left, Bottom = text.Bottom + area.Top });
        var texts = told.Concat(printed);
        var scale = Math.Min(1, (double)LongestSide / Math.Max(Width, Height));
        int width = Math.Max(1, (int)(Width * scale)), height = Math.Max(1, (int)(Height * scale));
        var small = new byte[width * height * Colours];
        for (var y = 0; y < height; y++)
        {
            for (var x = 0; x < width; x++)
            {
                Average(x * Width / width, y * Height / height, (x + 1) * Width / width, (y + 1) * Height / height, small.AsSpan(((y * width) + x) * Colours));
            }
        }
        using var packed = new MemoryStream();
        using (var packing = new ZLibStream(packed, CompressionLevel.Fastest))
        {
            packing.Write(small);
        }
        // Rounded outwards, so nothing sticks out from under what is hidden.
        return new PictureInfo(width, height, Convert.ToBase64String(packed.ToArray()), [.. texts.Select(text => text with
        {
            Left = (int)((text.Left - area.Left) * scale) - Margin, Top = (int)((text.Top - area.Top) * scale) - Margin,
            Right = (int)((text.Right - area.Left) * scale) + Margin, Bottom = (int)((text.Bottom - area.Top) * scale) + Margin,
        })]);
    }

    /// <summary>Averaging keeps thin lines visible.</summary>
    private void Average(int left, int top, int right, int bottom, Span<byte> colour)
    {
        int red = 0, green = 0, blue = 0, count = Math.Max(1, right - left) * Math.Max(1, bottom - top);
        for (var y = top; y < Math.Max(bottom, top + 1); y++)
        {
            for (var x = left; x < Math.Max(right, left + 1); x++)
            {
                var pixel = pixels[(y * Width) + x];
                red += (pixel >> 16) & 0xFF;
                green += (pixel >> 8) & 0xFF;
                blue += pixel & 0xFF;
            }
        }
        (colour[0], colour[1], colour[2]) = ((byte)(red / count), (byte)(green / count), (byte)(blue / count));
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
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool PrintWindow(nint window, nint context, uint how);
    [LibraryImport("gdi32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool GdiFlush();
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
