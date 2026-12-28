using System.Text.Json.Serialization;

namespace Jarvis.Desktop;

/// <summary>One line of JSON from Jarvis.</summary>
internal sealed record Request
{
    public int Id { get; init; }
    public string Action { get; init; } = "";
    public string App { get; init; } = "";
    public long Window { get; init; }
    public string Value { get; init; } = "";
}

/// <summary>One line of JSON back. An empty error means it worked.</summary>
internal sealed record Reply
{
    public int Id { get; init; }
    public string? Error { get; init; }
    public IReadOnlyList<AppInfo>? Apps { get; init; }
    public IReadOnlyList<WindowInfo>? Windows { get; init; }
    public int? Volume { get; init; }
    public IReadOnlyList<string>? MicrophoneUsers { get; init; }
}

/// <summary>Something the user did in the window. "size" only reports how large the page is.</summary>
internal sealed record Press
{
    public string Did { get; init; } = "";
    public string? Id { get; init; }
    public string? Text { get; init; }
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

internal sealed record WindowInfo(long Id, string Title, string App, bool Front, bool Minimised);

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
