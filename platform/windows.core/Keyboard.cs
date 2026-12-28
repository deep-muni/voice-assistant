namespace Jarvis.Desktop.Core;

/// <summary>Turns text and the names of keys into key presses, with the numbers that Windows has for them.</summary>
public sealed class Keyboard(IKeys keys)
{
    private const ushort Enter = 0x0D, Unused = 0xE8, BeforeF1 = 0x6F;
    private const int LastFunctionKey = 12;

    private static readonly Dictionary<string, ushort> Named = new()
    {
        ["ctrl"] = 0x11, ["shift"] = 0x10, ["alt"] = 0x12, ["win"] = 0x5B, ["enter"] = Enter, ["tab"] = 0x09, ["escape"] = 0x1B,
        ["space"] = 0x20, ["backspace"] = 0x08, ["delete"] = 0x2E, ["insert"] = 0x2D, ["home"] = 0x24, ["end"] = 0x23, ["pageup"] = 0x21,
        ["pagedown"] = 0x22, ["left"] = 0x25, ["right"] = 0x27, ["up"] = 0x26, ["down"] = 0x28, ["plus"] = 0xBB, ["minus"] = 0xBD,
    };

    public void Type(string text)
    {
        foreach (var letter in text.ReplaceLineEndings("\n"))
        {
            var key = letter == '\n' ? new KeyMove(Enter, default, true) : new KeyMove(0, letter, true);
            keys.Send([key, key with { IsDown = false }]);
        }
    }

    /// <summary>Keys held together, such as "ctrl+shift+s".</summary>
    public void Press(string names)
    {
        var held = names.Split('+').Select(Key).ToArray();
        keys.Send([.. held.Select(key => new KeyMove(key, default, true)), .. Enumerable.Reverse(held).Select(key => new KeyMove(key, default, false))]);
    }

    /// <summary>For Windows it counts as a key press, and no app reacts to it.</summary>
    public void TapUnusedKey() => keys.Send([new KeyMove(Unused, default, true), new KeyMove(Unused, default, false)]);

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
        return name.StartsWith('f') && byte.TryParse(name[1..], out var number) && number is >= 1 and <= LastFunctionKey
            ? (ushort)(BeforeF1 + number)
            : throw new DesktopException($"I don't know the key '{name}'.");
    }
}
