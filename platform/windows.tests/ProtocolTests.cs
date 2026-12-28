using System.Text.Json;
using System.Text.Json.Nodes;
using System.Text.Json.Serialization;
using Xunit;

namespace Jarvis.Desktop.Tests;

/// <summary>Keeps this helper to the examples in platform/protocol.json, as the tests of Jarvis do on the other side.</summary>
public class ProtocolTests
{
    private static readonly Messages Strict = new(new JsonSerializerOptions(Messages.Default.Options) { UnmappedMemberHandling = JsonUnmappedMemberHandling.Disallow, TypeInfoResolver = null });
    private static readonly JsonArray Exchanges = JsonNode.Parse(File.ReadAllText(Path.Combine(AppContext.BaseDirectory, "protocol.json")))!["exchanges"]!.AsArray();

    [Fact]
    public void Every_agreed_request_is_understood_completely()
    {
        foreach (var asked in Exchanges.Select(exchange => exchange!["request"]!))
        {
            var written = JsonSerializer.SerializeToNode(asked.Deserialize(Strict.Request)!, Strict.Request)!.AsObject();
            Assert.True(JsonNode.DeepEquals(asked, WithoutDefaults(written)), $"{asked.ToJsonString()} became {written.ToJsonString()}");
        }
    }

    [Fact]
    public void Every_reply_is_written_as_agreed()
    {
        foreach (var answer in Exchanges.Select(exchange => exchange!["reply"]!))
        {
            var written = JsonSerializer.SerializeToNode(answer.Deserialize(Strict.Reply)!, Strict.Reply);
            Assert.True(JsonNode.DeepEquals(answer, written), $"{answer.ToJsonString()} became {written!.ToJsonString()}");
        }
    }

    [Fact]
    public void Every_agreed_action_exists() =>
        Assert.All(Exchanges, exchange => Assert.True(Actions.Exists((string)exchange!["request"]!["action"]!)));

    /// <summary>Jarvis leaves out what has no value.</summary>
    private static JsonObject WithoutDefaults(JsonObject message)
    {
        foreach (var (name, value) in message.ToList())
        {
            if (value!.ToJsonString() is "0" or "\"\"" or "[]" or "false")
            {
                message.Remove(name);
            }
        }
        return message;
    }
}
