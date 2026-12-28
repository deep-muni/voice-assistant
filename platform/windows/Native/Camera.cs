using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;
using Jarvis.Desktop.Core;

namespace Jarvis.Desktop.Native;

/// <summary>Takes pictures of the screen.</summary>
internal sealed unsafe partial class Camera : ICamera
{
    private const uint CopyPixels = 0x00CC0020, WithItsContent = 2;
    private const int BytesPerPixel = 4;

    public Picture Of(Area area) => Taken(area, (screen, copy) => BitBlt(copy, 0, 0, area.Width, area.Height, screen, area.Left, area.Top, CopyPixels));

    public Picture Of(nint window, Area outline) => Taken(outline, (_, copy) => PrintWindow(window, copy, WithItsContent));

    private static Picture Taken(Area area, Func<nint, nint, bool> take)
    {
        var pixels = new int[area.Width * area.Height];
        var screen = GetDC(0);
        var copy = CreateCompatibleDC(screen);
        var format = new Format { Size = Unsafe.SizeOf<Format>(), Width = area.Width, Height = -area.Height, Planes = 1, BitsPerPixel = BytesPerPixel * 8 };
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
            new ReadOnlySpan<int>(bits, pixels.Length).CopyTo(pixels);
            return new Picture(area, pixels);
        }
        finally
        {
            DeleteObject(bitmap);
            DeleteDC(copy);
            _ = ReleaseDC(0, screen);
        }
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
