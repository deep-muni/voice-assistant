using System.Runtime.InteropServices;
using Jarvis.Desktop.Core;

namespace Jarvis.Desktop.Native;

/// <summary>Makes Windows report real pixels, so windows land in the right place on scaled screens.</summary>
static partial class Display
{
    const nint PerMonitorV2 = -4;

    public static void UseRealPixels() => SetProcessDpiAwarenessContext(PerMonitorV2);

    /// <summary>The area of all screens together, whose top left need not be 0, 0.</summary>
    public static Area AllScreens()
    {
        const int left = 76, top = 77, width = 78, height = 79;
        return new Area(GetSystemMetrics(left), GetSystemMetrics(top), GetSystemMetrics(left) + GetSystemMetrics(width), GetSystemMetrics(top) + GetSystemMetrics(height));
    }

    [LibraryImport("user32.dll")]
    private static partial int GetSystemMetrics(int which);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool SetProcessDpiAwarenessContext(nint context);
}
