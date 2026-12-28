using System.Diagnostics;
using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;
using Jarvis.Desktop.Core;

namespace Jarvis.Desktop.Native;

/// <summary>The windows of Windows.</summary>
internal sealed unsafe partial class WindowSystem : IWindowSystem
{
    private const int ShowMaximised = 3, ShowMinimised = 6, ShowRestored = 9;
    private const int ExtendedStyle = -20;
    private const long ToolWindow = 0x80;
    private const uint OwnerWindow = 4;
    private const int Cloaked = 14, VisibleFrame = 9, HiddenByShell = 2;
    private const uint NearestMonitor = 2;
    private const uint CloseMessage = 0x0010;
    private const uint RootOf = 2, RootOwnerOf = 3;
    private const uint KeepOrder = 0x0004, DoNotActivate = 0x0010;

    public IReadOnlyList<nint> All()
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

    public nint Front => GetForegroundWindow();

    public nint At(Point place) => WindowFromPoint(place);

    public bool Exists(nint window) => IsWindow(window);

    public bool IsVisible(nint window) => IsWindowVisible(window);

    /// <summary>Suspended Store apps look visible but are not. Windows on other desktops are hidden by the shell and still count.</summary>
    public bool IsHidden(nint window) => DwmGetWindowAttribute(window, Cloaked, out int cloaked, sizeof(int)) == 0 && cloaked is not (0 or HiddenByShell);

    public bool IsFolded(nint window) => IsIconic(window);

    public bool IsFull(nint window) => IsZoomed(window);

    public bool IsTool(nint window) => (GetWindowLongPtrW(window, ExtendedStyle) & ToolWindow) != 0;

    public nint Owner(nint window) => GetWindow(window, OwnerWindow);

    public nint Root(nint part) => GetAncestor(part, RootOf);

    public nint RootOwner(nint part) => GetAncestor(part, RootOwnerOf);

    public nint ActiveDialog(nint window) => GetLastActivePopup(window);

    public string Title(nint window)
    {
        Span<char> text = stackalloc char[256];
        fixed (char* start = text)
        {
            return new string(text[..GetWindowTextW(window, start, text.Length)]);
        }
    }

    public string ClassName(nint window)
    {
        Span<char> text = stackalloc char[256];
        fixed (char* start = text)
        {
            return new string(text[..GetClassNameW(window, start, text.Length)]);
        }
    }

    public string App(nint window)
    {
        GetWindowThreadProcessId(window, out var id);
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

    public Area? Outline(nint window) => GetWindowRect(window, out var area) ? (Area)area : null;

    public Area? Seen(nint window) => DwmGetWindowAttribute(window, VisibleFrame, out NativeArea seen, Unsafe.SizeOf<NativeArea>()) == 0 ? (Area)seen : null;

    public Area? WorkArea(nint window)
    {
        var monitor = new MonitorInfo { Size = Unsafe.SizeOf<MonitorInfo>() };
        return GetMonitorInfoW(MonitorFromWindow(window, NearestMonitor), ref monitor) ? (Area)monitor.WorkArea : null;
    }

    public void Activate(nint window) => SetForegroundWindow(window);

    public void Show(nint window, Showing how) => ShowWindow(window, how switch
    {
        Showing.Full => ShowMaximised,
        Showing.Folded => ShowMinimised,
        _ => ShowRestored,
    });

    public bool Place(nint window, Area outline) => SetWindowPos(window, 0, outline.Left, outline.Top, outline.Width, outline.Height, KeepOrder | DoNotActivate);

    public bool AskToClose(nint window) => PostMessageW(window, CloseMessage, 0, 0);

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
        public NativeArea Whole;
        public NativeArea WorkArea;
        public uint Flags;
    }

    [LibraryImport("user32.dll")]
    private static partial nint WindowFromPoint(NativePoint place);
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
    private static partial bool GetWindowRect(nint window, out NativeArea area);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool SetWindowPos(nint window, nint after, int x, int y, int width, int height, uint flags);
    [LibraryImport("dwmapi.dll")]
    private static partial int DwmGetWindowAttribute(nint window, int attribute, out int value, int size);
    [LibraryImport("dwmapi.dll")]
    private static partial int DwmGetWindowAttribute(nint window, int attribute, out NativeArea value, int size);
}
