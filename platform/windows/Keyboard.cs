using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;

namespace Jarvis.Desktop;

internal static unsafe partial class Keyboard
{
    private const ushort Windows = 0x5B, Control = 0x11, Left = 0x25, Right = 0x27, Unused = 0xE8;
    private const uint KeyboardInput = 1, Extended = 0x1, Release = 0x2, Character = 0x4;
    private const ushort Enter = 0x0D;

    private static readonly Dictionary<string, ushort> Named = new()
    {
        ["ctrl"] = Control, ["shift"] = 0x10, ["alt"] = 0x12, ["win"] = Windows, ["enter"] = Enter, ["tab"] = 0x09, ["escape"] = 0x1B,
        ["space"] = 0x20, ["backspace"] = 0x08, ["delete"] = 0x2E, ["insert"] = 0x2D, ["home"] = 0x24, ["end"] = 0x23, ["pageup"] = 0x21,
        ["pagedown"] = 0x22, ["left"] = Left, ["right"] = Right, ["up"] = 0x26, ["down"] = 0x28, ["plus"] = 0xBB, ["minus"] = 0xBD,
    };

    private static readonly HashSet<ushort> ExtendedKeys = [Left, Right, Windows, 0x21, 0x22, 0x23, 0x24, 0x26, 0x28, 0x2D, 0x2E];

    /// <summary>Windows has no public way to jump to a desktop, only this shortcut to the one beside it.</summary>
    public static void Type(string text)
    {
        foreach (var letter in text.ReplaceLineEndings("\n"))
        {
            if (letter == '\n')
            {
                Send(Down(Enter), Up(Enter));
                continue;
            }
            Send(Down(letter, Character), Up(letter, Character));
        }
    }

    /// <summary>Keys held together, such as "ctrl+shift+s".</summary>
    public static void Press(string keys)
    {
        var held = keys.Split('+').Select(Key).ToArray();
        Send([.. held.Select(key => Down(key)), .. Enumerable.Reverse(held).Select(key => Up(key))]);
    }

    private static ushort Key(string name)
    {
        if (Named.TryGetValue(name, out var key))
        {
            return key;
        }
        if (name.Length == 1 && char.IsAsciiLetterOrDigit(name[0]))
        {
            return char.ToUpperInvariant(name[0]);
        }
        const ushort beforeF1 = 0x6F;
        return name.StartsWith('f') && byte.TryParse(name[1..], out var number) && number is >= 1 and <= 12
            ? (ushort)(beforeF1 + number)
            : throw new DesktopException($"I don't know the key '{name}'.");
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

    private static Input Down(char letter, uint flags) => new() { Type = KeyboardInput, Letter = letter, Flags = flags };

    private static Input Up(char letter, uint flags) => new() { Type = KeyboardInput, Letter = letter, Flags = flags | Release };

    private static Input Down(ushort key) => new() { Type = KeyboardInput, Key = key, Flags = Flags(key) };

    private static Input Up(ushort key) => new() { Type = KeyboardInput, Key = key, Flags = Flags(key) | Release };

    private static uint Flags(ushort key) => ExtendedKeys.Contains(key) ? Extended : 0;

    /// <summary>The 64-bit INPUT structure for a key; its size covers the larger mouse variant.</summary>
    [StructLayout(LayoutKind.Explicit, Size = 40)]
    private struct Input
    {
        [FieldOffset(0)] public uint Type;
        [FieldOffset(8)] public ushort Key;
        [FieldOffset(10)] public ushort Letter;
        [FieldOffset(12)] public uint Flags;
    }

    [LibraryImport("user32.dll")]
    private static partial uint SendInput(uint count, Input* inputs, int size);
}
