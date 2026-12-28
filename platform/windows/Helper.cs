using System.Text.Json;
using Jarvis.Desktop.Core;

namespace Jarvis.Desktop;

/// <summary>Carries out one request for each line, until there are no more.</summary>
internal static class Helper
{
    public static void Run(TextReader input, TextWriter output, Core.Desktop desktop)
    {
        var actions = new Actions(desktop);
        // Listing the apps takes seconds, so it starts before anyone asks.
        _ = Task.Run(() => desktop.Apps.List());
        while (input.ReadLine() is { } line)
        {
            output.WriteLine(JsonSerializer.Serialize(Answer(line, actions), Messages.Default.Reply));
        }
    }

    private static Reply Answer(string line, Actions actions)
    {
        var id = 0;
        try
        {
            var request = JsonSerializer.Deserialize(line, Messages.Default.Request) ?? throw new DesktopException("The request was empty.");
            id = request.Id;
            return actions.Run(request) with { Id = id };
        }
        catch (Exception error)
        {
            return new Reply { Id = id, Error = error is DesktopException ? error.Message : $"{error.GetType().Name}: {error.Message}" };
        }
    }
}
