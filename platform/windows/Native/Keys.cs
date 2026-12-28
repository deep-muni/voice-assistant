using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;
using Jarvis.Desktop.Core;

namespace Jarvis.Desktop.Native;

/// <summary>Presses keys as if on the keyboard.</summary>
internal sealed unsafe partial class Keys : IKeys
{
    private const uint KeyboardInput = 1, Extended = 0x1, Release = 0x2, Character = 0x4;

    /// <summary>The arrows, the keys above them and the Windows key, which Windows tells from those of the number pad.</summary>
    private static readonly HashSet<ushort> ExtendedKeys = [0x25, 0x27, 0x5B, 0x21, 0x22, 0x23, 0x24, 0x26, 0x28, 0x2D, 0x2E];

    public void Send(IReadOnlyList<KeyMove> moves)
    {
        var inputs = moves.Select(ToInput).ToArray();
        fixed (Input* first = inputs)
        {
            if (SendInput((uint)inputs.Length, first, Unsafe.SizeOf<Input>()) != inputs.Length)
            {
                throw new DesktopException("Windows blocked the key press.");
            }
        }
    }

    private static Input ToInput(KeyMove move)
    {
        var flags = move.IsDown ? 0 : Release;
        if (move.Letter != default)
        {
            return new Input { Type = KeyboardInput, Letter = move.Letter, Flags = flags | Character };
        }
        return new Input { Type = KeyboardInput, Key = move.Key, Flags = flags | (ExtendedKeys.Contains(move.Key) ? Extended : 0) };
    }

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
