using System.Text.Json.Serialization;

namespace Jarvis.Desktop;

/// <summary>
/// One line of JSON from Jarvis. What it leaves out keeps the value given here, which only works for properties with "set":
/// those with "init" become null.
/// </summary>
internal sealed record Request
{
    public int Id { get; set; }
    public string Action { get; set; } = "";
    public string App { get; set; } = "";
    public long Window { get; set; }
    public string Value { get; set; } = "";

    /// <summary>The number of something in the window, as it was read, or 0.</summary>
    public int Element { get; set; }

    /// <summary>The name it had when it was read.</summary>
    public string Expected { get; set; } = "";
    public IReadOnlyList<int> Points { get; set; } = [];

    /// <summary>Jarvis knows that this goes to a terminal, and has asked where that is needed.</summary>
    public bool Terminal { get; set; }
}

/// <summary>One line of JSON back. An empty error means it worked.</summary>
internal sealed record Reply
{
    public int Id { get; init; }
    public string? Error { get; init; }
    public IReadOnlyList<AppInfo>? Apps { get; init; }
    public IReadOnlyList<WindowInfo>? Windows { get; init; }
    public IReadOnlyList<ElementInfo>? Elements { get; init; }
    public int? Volume { get; init; }

    /// <summary>Whether something new can be seen where a line was drawn.</summary>
    public bool? Appeared { get; init; }
    public PictureInfo? Picture { get; init; }

    public IReadOnlyList<string>? MicrophoneUsers { get; init; }

    /// <summary>What the speakers played, as 16-bit samples.</summary>
    public byte[]? Played { get; init; }
}

/// <summary>A picture of one window: red, green and blue for each pixel, zipped, and every text in it.</summary>
internal sealed record PictureInfo(int Width, int Height, string Pixels, IReadOnlyList<TextPlace> Texts);

/// <summary>Where a text can be seen. A secret one is hidden whatever it says.</summary>
internal sealed record TextPlace(string Text, bool IsSecret, int Left, int Top, int Right, int Bottom);

/// <summary>Something the user did in the window. "show" only reports which part of the page is in use.</summary>
internal sealed record Press
{
    public string Did { get; init; } = "";
    public string? Id { get; init; }
    public string? Text { get; init; }
    [JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingDefault)]
    public int Left { get; init; }
    [JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingDefault)]
    public int Top { get; init; }
    [JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingDefault)]
    public int Width { get; init; }
    [JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingDefault)]
    public int Height { get; init; }
    [JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingDefault)]
    public int Right { get; init; }
    [JsonIgnore(Condition = JsonIgnoreCondition.WhenWritingDefault)]
    public int Down { get; init; }
}

internal sealed record AppInfo(string Id, string Name);

/// <summary>An open window. The kind is terminal, browser, drawing or nothing.</summary>
internal sealed record WindowInfo(long Id, string Title, string App, string? Kind, bool Front, bool Minimised);

/// <summary>Something in a window. The value is what a field or document holds.</summary>
internal sealed record ElementInfo(int Number, string Kind, string Name, string Value, string State);

internal sealed class DesktopException(string message) : Exception(message);

/// <summary>Tells the page to which side of the orb it opens, and how much room is there.</summary>
internal sealed record Opening(bool Right, bool Up, int Room);

[JsonSourceGenerationOptions(PropertyNamingPolicy = JsonKnownNamingPolicy.CamelCase, DefaultIgnoreCondition = JsonIgnoreCondition.WhenWritingNull)]
[JsonSerializable(typeof(Request))]
[JsonSerializable(typeof(Reply))]
[JsonSerializable(typeof(Press))]
[JsonSerializable(typeof(Opening))]
[JsonSerializable(typeof(Point))]
internal sealed partial class Messages : JsonSerializerContext;
