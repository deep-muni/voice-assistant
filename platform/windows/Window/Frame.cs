using System.ComponentModel;
using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;
using Microsoft.Web.WebView2.Core;
using Jarvis.Desktop.Core;
using Jarvis.Desktop.Native;

namespace Jarvis.Desktop;

/// <summary>
/// A see-through window without a border, above the other windows. It is not in the taskbar and does not take the keyboard
/// until the user clicks it.
/// </summary>
internal sealed unsafe partial class Frame
{
    private const int NormalDpi = 96;
    private const string Name = "Jarvis";
    private const uint Topmost = 0x8, ToolWindow = 0x80, Popup = 0x80000000;
    private const int ShowWithoutActivating = 4;
    private const uint DoNotActivate = 0x10;
    private const int Destroyed = 0x2, CloseAsked = 0x10, SettingChanged = 0x1A, DisplayChanged = 0x7E, DpiChanged = 0x2E0;
    private const uint OnlyRegion = 0x1 | 0x2;
    private const uint NearestMonitor = 2;

    private static Frame? current;
    private CoreWebView2Controller? controller;
    private Area shown;
    private Spot spot;
    private Point grabbedAt;

    public Frame()
    {
        current = this;
        fixed (char* name = Name)
        {
            var kind = new WindowClass { Size = Unsafe.SizeOf<WindowClass>(), Procedure = &Receive, Instance = GetModuleHandleW(null), Name = name };
            if (RegisterClassExW(in kind) == 0)
            {
                throw new Win32Exception();
            }
            Handle = CreateWindowExW(Topmost | ToolWindow, name, name, Popup, 0, 0, 1, 1, 0, 0, kind.Instance, 0);
        }
        if (Handle == 0)
        {
            throw new Win32Exception();
        }
        MakeSeeThrough();
        Thread = new WindowThread(Handle);
    }

    /// <summary>The user wants to close the window, for example with Alt+F4.</summary>
    public event Action? Closing;

    /// <summary>The page may have to open to another side now.</summary>
    public event Action<Spot>? Placed;

    /// <summary>Where the user wants the middle of the orb, in real pixels.</summary>
    public Point? Chosen { get; set; }

    public nint Handle { get; }

    public WindowThread Thread { get; }

    public void Holds(CoreWebView2Controller content)
    {
        controller = content;
        // The orb decides which screen counts. Most of the window can be on another one.
        controller.ShouldDetectMonitorScaleChanges = false;
        Place();
        ShowWindow(Handle, ShowWithoutActivating);
        controller.IsVisible = true;
    }

    /// <summary>
    /// Shows only this part of the page, which is in the page's own pixels. The rest of the window is not there for the eye
    /// or for the mouse.
    /// </summary>
    public void Reveal(Area part)
    {
        shown = part;
        var real = spot.InWindow(part);
        // The window owns the region from now on.
        _ = SetWindowRgn(Handle, CreateRectRgn(real.Left, real.Top, real.Right, real.Bottom), true);
    }

    /// <summary>From now on, Drag keeps the orb under the same part of the mouse pointer.</summary>
    public void Grab()
    {
        GetCursorPos(out var pointer);
        grabbedAt = new Point(pointer.X - spot.Orb.X, pointer.Y - spot.Orb.Y);
    }

    public void Drag()
    {
        GetCursorPos(out var pointer);
        Chosen = new Point(pointer.X - grabbedAt.X, pointer.Y - grabbedAt.Y);
        Place();
    }

    /// <summary>Moves the orb by this much, in the page's own pixels.</summary>
    public void Nudge(int right, int down)
    {
        Chosen = new Point(spot.Orb.X + (int)(right * spot.Scale), spot.Orb.Y + (int)(down * spot.Scale));
        Place();
    }

    public void Close() => DestroyWindow(Handle);

    public void RunUntilClosed()
    {
        while (GetMessageW(out var message, 0, 0, 0) > 0)
        {
            TranslateMessage(in message);
            DispatchMessageW(in message);
        }
    }

    public void Place()
    {
        var monitor = new Monitor { Size = sizeof(Monitor) };
        // The main screen is the one that holds the point 0, 0.
        var screen = MonitorFromPoint(Chosen ?? default, NearestMonitor);
        if (controller is null || !GetMonitorInfoW(screen, ref monitor) || GetDpiForMonitor(screen, 0, out var dpi, out _) != 0)
        {
            return;
        }
        var before = spot.Scale;
        spot = Spot.On(monitor.WorkArea, (double)dpi / NormalDpi, Chosen);
        var window = spot.Window();
        var size = (Width: window.Right - window.Left, Height: window.Bottom - window.Top);
        SetWindowPos(Handle, -1, window.Left, window.Top, size.Width, size.Height, DoNotActivate);
        if (spot.Scale != before)
        {
            controller.RasterizationScale = spot.Scale;
            controller.Bounds = new System.Drawing.Rectangle(0, 0, size.Width, size.Height);
            Reveal(shown);
        }
        controller.NotifyParentWindowPositionChanged();
        Placed?.Invoke(spot);
    }

    /// <summary>Windows leaves out the background of a window whose blurred region is empty.</summary>
    private void MakeSeeThrough()
    {
        var nothing = CreateRectRgn(0, 0, -1, -1);
        var behind = new BlurBehind { Flags = OnlyRegion, Enable = 1, Region = nothing };
        _ = DwmEnableBlurBehindWindow(Handle, in behind);
        DeleteObject(nothing);
    }

    [UnmanagedCallersOnly(CallConvs = [typeof(CallConvStdcall)])]
    private static nint Receive(nint window, uint message, nint first, nint second)
    {
        switch (message)
        {
            case WindowThread.WorkWaiting:
                current?.Thread.DoWork();
                return 0;
            case SettingChanged or DisplayChanged or DpiChanged:
                current?.Place();
                return 0;
            case CloseAsked:
                current?.Closing?.Invoke();
                return 0;
            case Destroyed:
                current?.controller?.Close();
                PostQuitMessage(0);
                return 0;
            default:
                return DefWindowProcW(window, message, first, second);
        }
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct WindowClass
    {
        public int Size;
        public uint Style;
        public delegate* unmanaged[Stdcall]<nint, uint, nint, nint, nint> Procedure;
        public int ClassExtra, WindowExtra;
        public nint Instance, Icon, Cursor, Background;
        public char* Menu;
        public char* Name;
        public nint SmallIcon;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct BlurBehind
    {
        public uint Flags;
        public int Enable;
        public nint Region;
        public int WhenMaximised;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct Message
    {
        public nint Window;
        public uint Kind;
        public nint First, Second;
        public uint Time;
        public int X, Y;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct Monitor
    {
        public int Size;
        public NativeArea Whole, WorkArea;
        public uint Flags;
    }

    [LibraryImport("kernel32.dll", StringMarshalling = StringMarshalling.Utf16)]
    private static partial nint GetModuleHandleW(string? name);
    [LibraryImport("user32.dll", SetLastError = true)]
    private static partial ushort RegisterClassExW(in WindowClass kind);
    [LibraryImport("user32.dll", SetLastError = true)]
    private static partial nint CreateWindowExW(uint extendedStyle, char* kind, char* title, uint style, int x, int y, int width, int height, nint parent, nint menu, nint instance, nint parameter);
    [LibraryImport("user32.dll")]
    private static partial nint DefWindowProcW(nint window, uint message, nint first, nint second);
    [LibraryImport("user32.dll")]
    private static partial int GetMessageW(out Message message, nint window, uint first, uint last);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool TranslateMessage(in Message message);
    [LibraryImport("user32.dll")]
    private static partial nint DispatchMessageW(in Message message);
    [LibraryImport("user32.dll")]
    private static partial void PostQuitMessage(int code);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool DestroyWindow(nint window);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool ShowWindow(nint window, int how);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool SetWindowPos(nint window, nint after, int x, int y, int width, int height, uint flags);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool GetCursorPos(out NativePoint pointer);
    [LibraryImport("user32.dll")]
    private static partial nint MonitorFromPoint(NativePoint point, uint otherwise);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool GetMonitorInfoW(nint monitor, ref Monitor found);
    [LibraryImport("user32.dll")]
    private static partial int SetWindowRgn(nint window, nint region, [MarshalAs(UnmanagedType.Bool)] bool redraw);
    [LibraryImport("shcore.dll")]
    private static partial int GetDpiForMonitor(nint monitor, int kind, out uint across, out uint down);
    [LibraryImport("gdi32.dll")]
    private static partial nint CreateRectRgn(int left, int top, int right, int bottom);
    [LibraryImport("gdi32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool DeleteObject(nint made);
    [LibraryImport("dwmapi.dll")]
    private static partial int DwmEnableBlurBehindWindow(nint window, in BlurBehind behind);
}
