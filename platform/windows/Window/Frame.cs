using System.ComponentModel;
using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;
using Microsoft.Web.WebView2.Core;

namespace Jarvis.Desktop;

/// <summary>
/// A see-through window without a border, at the bottom of the main screen and above the other windows. It is not in the
/// taskbar and does not take the keyboard until the user clicks it.
/// </summary>
internal sealed unsafe partial class Frame
{
    private const int AboveTaskbar = 8, NormalDpi = 96;
    private const string Name = "Jarvis";
    private const uint Topmost = 0x8, ToolWindow = 0x80, Popup = 0x80000000;
    private const int ShowWithoutActivating = 4;
    private const uint DoNotActivate = 0x10;
    private const int Destroyed = 0x2, SettingChanged = 0x1A, DisplayChanged = 0x7E, DpiChanged = 0x2E0;
    private const uint OnlyRegion = 0x1 | 0x2;
    private const int WorkArea = 0x30;

    private static Frame? current;
    private CoreWebView2Controller? controller;
    private int width = 112, height = 104;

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

    public nint Handle { get; }

    public WindowThread Thread { get; }

    public void Holds(CoreWebView2Controller content)
    {
        controller = content;
        Place();
        ShowWindow(Handle, ShowWithoutActivating);
        controller.IsVisible = true;
    }

    /// <summary>Takes the size of the page, in the page's own pixels.</summary>
    public void Resize(int newWidth, int newHeight)
    {
        width = Math.Max(1, newWidth);
        height = Math.Max(1, newHeight);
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

    private void Place()
    {
        if (controller is null || !SystemParametersInfoW(WorkArea, 0, out var area, 0))
        {
            return;
        }
        var scale = (double)GetDpiForWindow(Handle) / NormalDpi;
        var size = (Width: Math.Min((int)Math.Ceiling(width * scale), area.Right - area.Left), Height: Math.Min((int)Math.Ceiling(height * scale), area.Bottom - area.Top));
        var left = area.Left + (area.Right - area.Left - size.Width) / 2;
        var top = area.Bottom - size.Height - (int)(AboveTaskbar * scale);
        SetWindowPos(Handle, -1, left, top, size.Width, size.Height, DoNotActivate);
        controller.Bounds = new System.Drawing.Rectangle(0, 0, size.Width, size.Height);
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
    private record struct Area(int Left, int Top, int Right, int Bottom);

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
    private static partial bool SystemParametersInfoW(uint action, uint size, out Area area, uint update);
    [LibraryImport("user32.dll")]
    private static partial uint GetDpiForWindow(nint window);
    [LibraryImport("gdi32.dll")]
    private static partial nint CreateRectRgn(int left, int top, int right, int bottom);
    [LibraryImport("gdi32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool DeleteObject(nint made);
    [LibraryImport("dwmapi.dll")]
    private static partial int DwmEnableBlurBehindWindow(nint window, in BlurBehind behind);
}
