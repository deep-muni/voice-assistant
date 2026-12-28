using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;

namespace Jarvis.Desktop;

/// <summary>Moves the mouse for a moment and puts it back where the user had it.</summary>
internal static unsafe partial class Mouse
{
    private const uint LeftDown = 0x2, LeftUp = 0x4, RightDown = 0x8, RightUp = 0x10, Wheel = 0x800;
    private const int Notch = 120, Notches = 5;
    private const double StepLength = 6;
    private static readonly TimeSpan Settle = TimeSpan.FromMilliseconds(25), EachStep = TimeSpan.FromMilliseconds(2);

    public static void Click(nint window, int x, int y, string how) => At(window, x, y, () =>
    {
        var (down, up) = how == "right" ? (RightDown, RightUp) : (LeftDown, LeftUp);
        Send(down);
        Send(up);
        if (how == "double")
        {
            Send(down);
            Send(up);
        }
        Thread.Sleep(Settle);
    });

    public static void Drag(nint window, IReadOnlyList<(int X, int Y)> points) => At(window, points[0].X, points[0].Y, () =>
    {
        Send(LeftDown);
        try
        {
            Thread.Sleep(Settle);
            foreach (var (from, to) in points.Zip(points.Skip(1)))
            {
                var steps = Math.Max(1, (int)(Math.Sqrt(Math.Pow(to.X - from.X, 2) + Math.Pow(to.Y - from.Y, 2)) / StepLength));
                for (var step = 1; step <= steps; step++)
                {
                    SetCursorPos(from.X + ((to.X - from.X) * step / steps), from.Y + ((to.Y - from.Y) * step / steps));
                    Send(0x1);
                    Thread.Sleep(EachStep);
                }
            }
            Thread.Sleep(Settle);
        }
        finally
        {
            Send(LeftUp);
        }
        Thread.Sleep(Settle);
    });

    public static void Scroll(nint window, int x, int y, string direction) => At(window, x, y, () =>
    {
        Send(Wheel, direction switch
        {
            "up" => Notch * Notches,
            "down" => -Notch * Notches,
            _ => throw new DesktopException($"I can't scroll '{direction}'."),
        });
        Thread.Sleep(Settle);
    });

    /// <summary>Does nothing when another window covers the place.</summary>
    private static void At(nint window, int x, int y, Action act)
    {
        GetCursorPos(out var before);
        SetCursorPos(x, y);
        try
        {
            Thread.Sleep(Settle);
            if (!OpenWindows.Belongs(WindowFromPoint(new Position(x, y)), window))
            {
                throw new DesktopException("Another window covers that place.");
            }
            act();
        }
        finally
        {
            SetCursorPos(before.X, before.Y);
        }
    }

    private static void Send(uint flags, int amount = 0)
    {
        var input = new Input { Flags = flags, Amount = amount };
        if (SendInput(1, &input, Unsafe.SizeOf<Input>()) != 1)
        {
            throw new DesktopException("Windows blocked the mouse.");
        }
    }

    /// <summary>The 64-bit INPUT structure for the mouse, whose type is 0.</summary>
    [StructLayout(LayoutKind.Explicit, Size = 40)]
    private struct Input
    {
        [FieldOffset(16)] public int Amount;
        [FieldOffset(20)] public uint Flags;
    }

    [StructLayout(LayoutKind.Sequential)]
    private readonly record struct Position(int X, int Y);

    [LibraryImport("user32.dll")]
    private static partial uint SendInput(uint count, Input* inputs, int size);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool SetCursorPos(int x, int y);
    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool GetCursorPos(out Position position);
    [LibraryImport("user32.dll")]
    private static partial nint WindowFromPoint(Position position);
}
