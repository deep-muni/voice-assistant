using System.Text.Json.Serialization;
using Jarvis.Desktop.Core;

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

/// <summary>Tells the page to which side of the orb it opens, and how much room is there.</summary>
internal sealed record Opening(bool Right, bool Up, int Room);

[JsonSourceGenerationOptions(PropertyNamingPolicy = JsonKnownNamingPolicy.CamelCase, DefaultIgnoreCondition = JsonIgnoreCondition.WhenWritingNull)]
[JsonSerializable(typeof(Request))]
[JsonSerializable(typeof(Reply))]
[JsonSerializable(typeof(Press))]
[JsonSerializable(typeof(Opening))]
[JsonSerializable(typeof(Point))]
internal sealed partial class Messages : JsonSerializerContext;
