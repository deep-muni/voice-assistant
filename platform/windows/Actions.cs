using Jarvis.Desktop.Core;

namespace Jarvis.Desktop;

/// <summary>Everything Jarvis can ask this program to do. Anything else is refused.</summary>
internal sealed class Actions(Core.Desktop desktop)
{
    private static readonly Dictionary<string, Func<Core.Desktop, Request, Reply>> Known = new()
    {
        ["apps"] = (desktop, request) => new Reply { Apps = desktop.Apps.List(fresh: request.Value == "fresh") },
        ["open"] = (desktop, request) => Done(() => desktop.Apps.Open(request.App)),
        ["browse"] = (desktop, request) => Done(() => desktop.Surroundings.Browse(request.Value)),
        ["windows"] = (desktop, _) => new Reply { Windows = desktop.Windows.List() },
        ["front"] = (desktop, request) => Done(() => desktop.Windows.BringToFront((nint)request.Window)),
        ["arrange"] = (desktop, request) => Done(() => desktop.Windows.Arrange((nint)request.Window, request.Value)),
        ["close"] = (desktop, request) => Done(() => desktop.Windows.Close((nint)request.Window)),
        ["desktop"] = (desktop, request) => Done(() => desktop.Surroundings.GoToDesktop(request.Value)),
        ["read"] = (desktop, request) => new Reply { Elements = desktop.Screen.Read((nint)request.Window) },
        ["picture"] = (desktop, request) => new Reply { Picture = desktop.Picture((nint)request.Window) },
        ["click"] = (desktop, request) => Done(() => desktop.Screen.Click((nint)request.Window, request.Element, request.Expected, request.Value, request.Points)),
        ["type"] = (desktop, request) => Done(() => desktop.Screen.Type((nint)request.Window, request.Element, request.Expected, request.Value, request.Terminal)),
        ["press"] = (desktop, request) => Done(() => desktop.Screen.Press((nint)request.Window, request.Value, request.Terminal)),
        ["drag"] = (desktop, request) => new Reply { Appeared = desktop.Screen.Draw((nint)request.Window, request.Element, request.Expected, request.Points) },
        ["scroll"] = (desktop, request) => Done(() => desktop.Screen.Scroll((nint)request.Window, request.Element, request.Value)),
        ["wallpaper"] = (desktop, _) => Done(desktop.Surroundings.ChangeWallpaper),
        ["microphone"] = (desktop, _) => new Reply { MicrophoneUsers = desktop.Surroundings.MicrophoneUsers() },
        ["played"] = (desktop, request) => new Reply { Played = desktop.Speakers.Played(request.Value) },
        ["volume"] = (desktop, request) => new Reply { Volume = desktop.Surroundings.ChangeVolume(request.Value) },
        ["media"] = (desktop, request) => Done(() => desktop.Media.Change(request.Value)),
    };

    public Reply Run(Request request) =>
        Known.TryGetValue(request.Action, out var action)
            ? action(desktop, request)
            : throw new DesktopException($"There is no action called '{request.Action}'.");

    private static Reply Done(Action action)
    {
        action();
        return new Reply();
    }
}
