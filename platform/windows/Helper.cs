using System.Text.Json;

namespace Jarvis.Desktop;

/// <summary>Carries out one request for each line, until there are no more.</summary>
internal static class Helper
{
    public static void Run(TextReader input, TextWriter output)
    {
        _ = Task.Run(() => InstalledApps.List());
        while (input.ReadLine() is { } line)
        {
            output.WriteLine(JsonSerializer.Serialize(Answer(line), Messages.Default.Reply));
        }
    }

    private static Reply Answer(string line)
    {
        var id = 0;
        try
        {
            var request = JsonSerializer.Deserialize(line, Messages.Default.Request) ?? throw new DesktopException("The request was empty.");
            id = request.Id;
            return Actions.Run(request) with { Id = id };
        }
        catch (Exception error)
        {
            return new Reply { Id = id, Error = error is DesktopException ? error.Message : $"{error.GetType().Name}: {error.Message}" };
        }
    }
}
