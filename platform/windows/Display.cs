using System.Runtime.InteropServices;

namespace Jarvis.Desktop;

/// <summary>Makes Windows report real pixels, so windows land in the right place on scaled screens.</summary>
static partial class Display
{
    const nint PerMonitorV2 = -4;

    public static void UseRealPixels() => SetProcessDpiAwarenessContext(PerMonitorV2);

    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool SetProcessDpiAwarenessContext(nint context);
}
