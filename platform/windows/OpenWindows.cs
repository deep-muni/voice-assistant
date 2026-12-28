using System.Diagnostics;
using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;

namespace Jarvis.Desktop;

/// <summary>The windows a person would see in the taskbar.</summary>
internal static unsafe partial class OpenWindows
{
    private const int ShowMaximised = 3, ShowMinimised = 6, ShowRestored = 9;
    private const int ExtendedStyle = -20;
    private const long ToolWindow = 0x80;
    private const uint OwnerWindow = 4;
    private const int Cloaked = 14, VisibleFrame = 9;
    private const uint NearestMonitor = 2;
    private const uint CloseMessage = 0x0010;
    private const uint Root = 2, RootOwner = 3;
    private const uint KeepOrder = 0x0004, DoNotActivate = 0x0010;
    private const string InsideOfStoreApp = "Windows.UI.Core.CoreWindow";
    private static readonly TimeSpan FrontWait = TimeSpan.FromMilliseconds(600);

    public static IReadOnlyList<WindowInfo> List()
    {
        var front = GetForegroundWindow();
        return [.. All().Where(IsInTaskbar).Select(window => Describe(window, front))];
    }

    private static List<nint> All()
    {
        var handles = new List<nint>();
        var collected = GCHandle.Alloc(handles);
        try
        {
            EnumWindows(&Collect, GCHandle.ToIntPtr(collected));
        }
        finally
        {
            collected.Free();
        }
        return handles;
    }

    public static void BringToFront(nint window)
    {
        MustExist(window);
        if (IsIconic(window))
        {
            ShowWindow(window, ShowRestored);
        }
        SetForegroundWindow(ToAnswer(window));
        if (!IsInFront(window))
        {
            // Windows only lets the program that got the last key press change the front window.
            Keyboard.TapUnusedKey();
            SetForegroundWindow(ToAnswer(window));
        }
        if (!IsInFront(window))
        {
            // Windows also puts a window in front when it is unfolded from the taskbar.
            var whole = IsZoomed(window) ? ShowMaximised : ShowRestored;
            ShowWindow(window, ShowMinimised);
            ShowWindow(window, whole);
            SetForegroundWindow(ToAnswer(window));
        }
        if (!IsInFront(window))
        {
            throw new DesktopException("Windows did not let me bring that window to the front.");
        }
    }

    /// <summary>The open dialog of a window, or the window itself. A dialog that is not active can ignore its own buttons.</summary>
    private static nint ToAnswer(nint window)
    {
        var dialog = GetLastActivePopup(window);
        return IsWindowVisible(dialog) ? dialog : window;
    }

    /// <summary>The same as its close button, so the app can still ask to save.</summary>
    public static void Close(nint window)
    {
        MustExist(window);
        if (!PostMessageW(window, CloseMessage, 0, 0))
        {
            throw new DesktopException("Windows did not let me close that window.");
        }
    }

    public static void Arrange(nint window, string place)
    {
        MustExist(window);
        switch (place)
        {
            case "maximise": ShowWindow(window, ShowMaximised); break;
            case "minimise": ShowWindow(window, ShowMinimised); break;
            case "left": FillHalf(window, leftHalf: true); break;
            case "right": FillHalf(window, leftHalf: false); break;
            default: throw new DesktopException($"I can't put a window '{place}'.");
        }
    }

    private static void FillHalf(nint window, bool leftHalf)
    {
        ShowWindow(window, ShowRestored);
        var monitor = new MonitorInfo { Size = Unsafe.SizeOf<MonitorInfo>() };
        if (!GetMonitorInfoW(MonitorFromWindow(window, NearestMonitor), ref monitor))
        {
            throw new DesktopException("I could not find the screen that window is on.");
        }
        var area = monitor.WorkArea;
        var half = (area.Right - area.Left) / 2;
        var target = leftHalf ? area with { Right = area.Left + half } : area with { Left = area.Left + half };

        // A window is a little larger than it looks; without this there is a gap around it.
        GetWindowRect(window, out var full);
        var visible = DwmGetWindowAttribute(window, VisibleFrame, out Area seen, Unsafe.SizeOf<Area>()) == 0 ? seen : full;
        var left = target.Left - (visible.Left - full.Left);
        var top = target.Top - (visible.Top - full.Top);
        var right = target.Right + (full.Right - visible.Right);
        var bottom = target.Bottom + (full.Bottom - visible.Bottom);
        if (!SetWindowPos(window, 0, left, top, right - left, bottom - top, KeepOrder | DoNotActivate))
        {
            throw new DesktopException("Windows did not let me move that window.");
        }
    }

    private static bool IsInFront(nint window)
    {
        var waited = Stopwatch.StartNew();
        while (!Belongs(GetForegroundWindow(), window) && waited.Elapsed < FrontWait)
        {
            Thread.Sleep(20);
        }
        return Belongs(GetForegroundWindow(), window);
    }

    /// <summary>A dialog or menu belongs to the window it was opened from.</summary>
    public static bool Belongs(nint part, nint window) => part == window || GetAncestor(part, Root) == window || GetAncestor(part, RootOwner) == window;

    public static void MustBeInFront(nint window)
    {
        if (!Belongs(GetForegroundWindow(), window))
        {
            throw new DesktopException("Another window came to the front.");
        }
    }

    /// <summary>Its open dialogs and menus first, because those are what the user has to deal with.</summary>
    public static IReadOnlyList<nint> WithItsDialogs(nint window) =>
        [.. All().Where(part => part != window && IsWindowVisible(part) && !IsHiddenByWindows(part) && GetAncestor(part, RootOwner) == window), window];

    public static Area Size(nint window) =>
        GetWindowRect(window, out var area) ? area : throw new DesktopException("That window is no longer open.");

    /// <summary>Fails when another window covers the place.</summary>
    public static void MustShow(nint window, Point place)
    {
        if (!Belongs(WindowFromPoint(place), window))
        {
            throw new DesktopException("Another window covers that place.");
        }
    }

    public static void MustExist(nint window)
    {
        if (!IsWindow(window))
        {
            throw new DesktopException("That window is no longer open.");
        }
    }

    private static bool IsInTaskbar(nint window) =>
        IsWindowVisible(window)
        && GetWindow(window, OwnerWindow) == 0
        && (GetWindowLongPtrW(window, ExtendedStyle) & ToolWindow) == 0
        && !IsHiddenByWindows(window)
        && ClassName(window) != InsideOfStoreApp
        && Title(window).Length > 0;

    /// <summary>Suspended Store apps look visible but are not. Windows on other desktops are hidden by the shell and still count.</summary>
    private static bool IsHiddenByWindows(nint window)
    {
        const int hiddenByShell = 2;
        return DwmGetWindowAttribute(window, Cloaked, out int cloaked, sizeof(int)) == 0 && cloaked != 0 && cloaked != hiddenByShell;
    }

    private static WindowInfo Describe(nint window, nint front)
    {
        GetWindowThreadProcessId(window, out var process);
        var app = ProcessName(process);
        return new WindowInfo(window, Title(window), app, WindowKinds.Of(app, ClassName(window)), Belongs(front, window), IsIconic(window));
    }

    private static string ProcessName(uint id)
    {
        try
        {
            using var process = Process.GetProcessById((int)id);
            return process.ProcessName;
        }
        catch (ArgumentException)
        {
            return "";
        }
    }

    private static string Title(nint window)
    {
        Span<char> text = stackalloc char[256];
        fixed (char* start = text)
        {
            return new string(text[..GetWindowTextW(window, start, text.Length)]);
        }
    }

    private static string ClassName(nint window)
    {
        Span<char> text = stackalloc char[256];
        fixed (char* start = text)
        {
            return new string(text[..GetClassNameW(window, start, text.Length)]);
        }
    }

    [UnmanagedCallersOnly(CallConvs = [typeof(CallConvStdcall)])]
    private static int Collect(nint window, nint state)
    {
        ((List<nint>)GCHandle.FromIntPtr(state).Target!).Add(window);
        return 1;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct MonitorInfo
    {
        public int Size;
        public Area Whole;
        public Area WorkArea;
        public uint Flags;
    }

    [LibraryImport("user32.dll")]
    private static partial nint WindowFromPoint(Point place);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool EnumWindows(delegate* unmanaged[Stdcall]<nint, nint, int> callback, nint state);
    [LibraryImport("user32.dll")]
    private static partial nint GetForegroundWindow();
    [LibraryImport("user32.dll")]
    private static partial nint GetLastActivePopup(nint window);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool SetForegroundWindow(nint window);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool ShowWindow(nint window, int how);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool IsWindow(nint window);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool IsWindowVisible(nint window);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool IsIconic(nint window);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool IsZoomed(nint window);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool PostMessageW(nint window, uint message, nint first, nint second);
    [LibraryImport("user32.dll")]
    private static partial nint GetAncestor(nint window, uint which);
    [LibraryImport("user32.dll")]
    private static partial nint GetWindow(nint window, uint relation);
    [LibraryImport("user32.dll")]
    private static partial nint GetWindowLongPtrW(nint window, int index);
    [LibraryImport("user32.dll")]
    private static partial int GetWindowTextW(nint window, char* text, int size);
    [LibraryImport("user32.dll")]
    private static partial int GetClassNameW(nint window, char* text, int size);
    [LibraryImport("user32.dll")]
    private static partial uint GetWindowThreadProcessId(nint window, out uint process);
    [LibraryImport("user32.dll")]
    private static partial nint MonitorFromWindow(nint window, uint fallback);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool GetMonitorInfoW(nint monitor, ref MonitorInfo info);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool GetWindowRect(nint window, out Area area);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool SetWindowPos(nint window, nint after, int x, int y, int width, int height, uint flags);
    [LibraryImport("dwmapi.dll")]
    private static partial int DwmGetWindowAttribute(nint window, int attribute, out int value, int size);
    [LibraryImport("dwmapi.dll")]
    private static partial int DwmGetWindowAttribute(nint window, int attribute, out Area value, int size);
}
