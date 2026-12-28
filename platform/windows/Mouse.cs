using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;

namespace Jarvis.Desktop;

/// <summary>Moves the mouse for a moment and puts it back where the user had it.</summary>
internal static unsafe partial class Mouse
{
    private const uint Moved = 0x1, LeftDown = 0x2, LeftUp = 0x4, RightDown = 0x8, RightUp = 0x10, Wheel = 0x800, OnAllScreens = 0x4000, ToAPlace = 0x8000;
    private const int Notch = 120, Notches = 5;
    private static readonly TimeSpan Settle = TimeSpan.FromMilliseconds(25);

    public static void Click(nint window, int x, int y, string how)
    {
        var (down, up) = how == "right" ? (RightDown, RightUp) : (LeftDown, LeftUp);
        At(window, x, y, how == "double" ? [new() { Flags = down }, new() { Flags = up }, new() { Flags = down }, new() { Flags = up }] : [new() { Flags = down }, new() { Flags = up }]);
    }

    public static void Scroll(nint window, int x, int y, string direction) => At(window, x, y, new Input
    {
        Flags = Wheel,
        Amount = direction switch
        {
            "up" => Notch * Notches,
            "down" => -Notch * Notches,
            _ => throw new DesktopException($"I can't scroll '{direction}'."),
        },
    });

    /// <summary>Windows takes all of it in one piece, so a hand on the mouse can't get in between and move the click elsewhere.</summary>
    private static void At(nint window, int x, int y, params ReadOnlySpan<Input> actions)
    {
        OpenWindows.MustShow(window, new Point(x, y));
        GetCursorPos(out var before);
        var all = Display.AllScreens();
        ReadOnlySpan<Input> inputs = [new Input { X = Share(x - all.Left, all.Right - all.Left), Y = Share(y - all.Top, all.Bottom - all.Top), Flags = Moved | ToAPlace | OnAllScreens }, .. actions];
        fixed (Input* first = inputs)
        {
            if (SendInput((uint)inputs.Length, first, Unsafe.SizeOf<Input>()) != inputs.Length)
            {
                throw new DesktopException("Windows blocked the mouse.");
            }
        }
        Thread.Sleep(Settle);
        SetCursorPos(before.X, before.Y);
    }

    /// <summary>Windows wants places as parts of 65536, whatever the size of the screens. The middle of a pixel avoids its neighbour.</summary>
    private static int Share(int place, int whole) => (int)(((place * 2L) + 1) * 32768 / whole);

    /// <summary>The 64-bit INPUT structure for the mouse, whose type is 0.</summary>
    [StructLayout(LayoutKind.Explicit, Size = 40)]
    private struct Input
    {
        [FieldOffset(8)] public int X;
        [FieldOffset(12)] public int Y;
        [FieldOffset(16)] public int Amount;
        [FieldOffset(20)] public uint Flags;
    }

    [LibraryImport("user32.dll")]
    private static partial uint SendInput(uint count, Input* inputs, int size);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool SetCursorPos(int x, int y);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool GetCursorPos(out Point position);
}
