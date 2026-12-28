namespace Jarvis.Desktop;

/// <summary>Everything Jarvis can ask this program to do. Anything else is refused.</summary>
internal static class Actions
{
    private static readonly Dictionary<string, Func<Request, Reply>> Known = new()
    {
        ["apps"] = request => new Reply { Apps = InstalledApps.List(fresh: request.Value == "fresh") },
        ["open"] = request => Done(() => InstalledApps.Open(request.App)),
        ["browse"] = request => Done(() => Browser.Open(request.Value)),
        ["windows"] = _ => new Reply { Windows = OpenWindows.List() },
        ["front"] = request => Done(() => OpenWindows.BringToFront((nint)request.Window)),
        ["arrange"] = request => Done(() => OpenWindows.Arrange((nint)request.Window, request.Value)),
        ["close"] = request => Done(() => OpenWindows.Close((nint)request.Window)),
        ["desktop"] = request => Done(() => Keyboard.SwitchDesktop(request.Value)),
        ["microphone"] = _ => new Reply { MicrophoneUsers = Microphone.Users() },
        ["volume"] = request => new Reply { Volume = Sound.Change(request.Value) },
    };

    public static Reply Run(Request request) =>
        Known.TryGetValue(request.Action, out var action)
            ? action(request)
            : throw new DesktopException($"There is no action called '{request.Action}'.");

    private static Reply Done(Action action)
    {
        action();
        return new Reply();
    }
}
