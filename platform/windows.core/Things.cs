namespace Jarvis.Desktop.Core;

/// <summary>Something could not be done. The message is written for Jarvis to understand and tell.</summary>
public class DesktopException(string message) : Exception(message);

/// <summary>What was read earlier is not there any more.</summary>
public sealed class GoneException() : DesktopException("That is no longer there. Read the window again.");

public readonly record struct Point(int X, int Y);

public readonly record struct Area(int Left, int Top, int Right, int Bottom)
{
    public int Width => Right - Left;
    public int Height => Bottom - Top;
}

public sealed record AppInfo(string Id, string Name);

/// <summary>An open window. The kind is terminal, browser, drawing or nothing.</summary>
public sealed record WindowInfo(long Id, string Title, string App, string? Kind, bool Front, bool Minimised);

/// <summary>Something in a window. The value is what a field or document holds.</summary>
public sealed record ElementInfo(int Number, string Kind, string Name, string Value, string State);

/// <summary>A picture of one window: red, green and blue for each pixel, zipped, and every text in it.</summary>
public sealed record PictureInfo(int Width, int Height, byte[] Pixels, IReadOnlyList<TextPlace> Texts);

/// <summary>Where a text can be seen. A secret one is hidden whatever it says.</summary>
public sealed record TextPlace(string Text, bool IsSecret, int Left, int Top, int Right, int Bottom);
