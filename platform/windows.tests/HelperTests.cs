using System.Text.Json;
using Jarvis.Desktop.Core;
using Xunit;

namespace Jarvis.Desktop.Tests;

public class HelperTests
{
    private readonly PretendComputer computer = new();

    [Fact]
    public void A_bad_line_gets_an_error_and_the_next_one_still_an_answer()
    {
        var replies = Answers("nonsense", """{"id":2,"action":"explode"}""", """{"id":3,"action":"browse","value":"file:///C:/Windows"}""");
        Assert.Equal([0, 2, 3], replies.Select(reply => reply.Id));
        Assert.All(replies, reply => Assert.NotEmpty(reply.Error!));
        Assert.Contains("explode", replies[1].Error);
    }

    [Fact]
    public void Requests_are_carried_out_one_after_the_other()
    {
        computer.Installed.Add(new AppInfo("notepad-id", "Notepad"));
        computer.Opens(7, "Shopping").Has(ThingType.Field, "Text editor", "Milk");
        var replies = Answers(
            """{"id":1,"action":"open","app":"notepad-id"}""", """{"id":2,"action":"read","window":7}""",
            """{"id":3,"action":"type","window":7,"element":1,"expected":"Text editor","value":"!"}""", """{"id":4,"action":"volume","value":"up"}""");
        Assert.All(replies, reply => Assert.Null(reply.Error));
        Assert.Equal("Milk", replies[1].Elements!.Single().Value);
        Assert.Equal((60, "!", "notepad-id"), (replies[3].Volume, computer.Typed, computer.Started.Single()));
    }

    private List<Reply> Answers(params string[] lines)
    {
        using var output = new StringWriter();
        Helper.Run(new StringReader(string.Join('\n', lines)), output, computer.Desktop);
        return [.. output.ToString().Split(Environment.NewLine, StringSplitOptions.RemoveEmptyEntries).Select(line => JsonSerializer.Deserialize(line, Messages.Default.Reply)!)];
    }
}
