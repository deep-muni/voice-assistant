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
        ["desktop"] = request => Done(() => Desktops.GoTo(request.Value)),
        ["read"] = request => new Reply { Elements = Screen.Read((nint)request.Window) },
        ["picture"] = request => new Reply { Picture = Picture.Of((nint)request.Window).Shrunk(Screen.Texts((nint)request.Window)) },
        ["click"] = request => Done(() => Screen.Click((nint)request.Window, request.Element, request.Expected, request.Value, request.Points)),
        ["type"] = request => Done(() => Screen.Type((nint)request.Window, request.Element, request.Expected, request.Value, request.Terminal)),
        ["press"] = request => Done(() => Screen.Press((nint)request.Window, request.Value, request.Terminal)),
        ["drag"] = request => new Reply { Appeared = Screen.Draw((nint)request.Window, request.Element, request.Expected, request.Points) },
        ["scroll"] = request => Done(() => Screen.Scroll((nint)request.Window, request.Element, request.Value)),
        ["wallpaper"] = _ => Done(Wallpaper.Change),
        ["microphone"] = _ => new Reply { MicrophoneUsers = Microphone.Users() },
        ["played"] = request => new Reply { Played = Speakers.Played(request.Value) },
        ["volume"] = request => new Reply { Volume = Sound.Change(request.Value) },
    };

    public static bool Exists(string action) => Known.ContainsKey(action);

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
