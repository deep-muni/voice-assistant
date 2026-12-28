using System.Text.Json;
using Xunit;

namespace Jarvis.Desktop.Tests;

public class HelperTests
{
    [Fact]
    public void A_bad_line_gets_an_error_and_the_next_one_still_an_answer()
    {
        var replies = Answers("nonsense", """{"id":2,"action":"explode"}""", """{"id":3,"action":"browse","value":"file:///C:/Windows"}""");
        Assert.Equal([0, 2, 3], replies.Select(reply => reply.Id));
        Assert.All(replies, reply => Assert.NotEmpty(reply.Error!));
        Assert.Contains("explode", replies[1].Error);
    }

    [Fact]
    public void An_unknown_key_is_refused_before_anything_is_pressed()
    {
        var refusal = Assert.Throws<DesktopException>(() => Keyboard.Press("ctrl+hyper"));
        Assert.Contains("hyper", refusal.Message);
    }

    [Theory]
    [InlineData("anything", "ConsoleWindowClass", "terminal")]
    [InlineData("WindowsTerminal", "", "terminal")]
    [InlineData("MSEdge", "Chrome_WidgetWin_1", "browser")]
    [InlineData("mspaint", "", "drawing")]
    public void A_window_for_which_other_rules_count_is_recognised(string app, string windowClass, string kind) =>
        Assert.Equal(kind, WindowKinds.Of(app, windowClass));

    [Theory]
    [InlineData("\"C:\\Program Files\\Example\\browser.exe\" --start", "browser")]
    [InlineData("C:\\Example\\browser.exe", "browser")]
    [InlineData("C:\\Example\\Browser.EXE", "Browser")]
    [InlineData("", "")]
    public void The_program_is_found_in_how_windows_starts_it(string commandLine, string program) =>
        Assert.Equal(program, WindowKinds.ProgramIn(commandLine));

    private static List<Reply> Answers(params string[] lines)
    {
        using var output = new StringWriter();
        Helper.Run(new StringReader(string.Join('\n', lines)), output);
        return [.. output.ToString().Split(Environment.NewLine, StringSplitOptions.RemoveEmptyEntries).Select(line => JsonSerializer.Deserialize(line, Messages.Default.Reply)!)];
    }
}
