using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;

namespace Jarvis.Desktop;

internal static unsafe partial class Keyboard
{
    private const ushort Windows = 0x5B, Control = 0x11, Left = 0x25, Right = 0x27, Unused = 0xE8;
    private const uint KeyboardInput = 1, Extended = 0x1, Release = 0x2;

    /// <summary>Windows has no public way to jump to a desktop, only this shortcut to the one beside it.</summary>
    public static void SwitchDesktop(string direction)
    {
        var arrow = direction switch
        {
            "next" => Right,
            "previous" => Left,
            _ => throw new DesktopException($"I can't go to the '{direction}' desktop."),
        };
        Send(Down(Windows), Down(Control), Down(arrow), Up(arrow), Up(Control), Up(Windows));
    }

    public static void TapUnusedKey() => Send(Down(Unused), Up(Unused));

    private static void Send(params ReadOnlySpan<Input> inputs)
    {
        fixed (Input* first = inputs)
        {
            if (SendInput((uint)inputs.Length, first, Unsafe.SizeOf<Input>()) != inputs.Length)
            {
                throw new DesktopException("Windows blocked the key press.");
            }
        }
    }

    private static Input Down(ushort key) => new() { Type = KeyboardInput, Key = key, Flags = Flags(key) };

    private static Input Up(ushort key) => new() { Type = KeyboardInput, Key = key, Flags = Flags(key) | Release };

    private static uint Flags(ushort key) => key is Left or Right or Windows ? Extended : 0;

    /// <summary>The 64-bit INPUT structure for a key; its size covers the larger mouse variant.</summary>
    [StructLayout(LayoutKind.Explicit, Size = 40)]
    private struct Input
    {
        [FieldOffset(0)] public uint Type;
        [FieldOffset(8)] public ushort Key;
        [FieldOffset(12)] public uint Flags;
    }

    [LibraryImport("user32.dll")]
    private static partial uint SendInput(uint count, Input* inputs, int size);
}
