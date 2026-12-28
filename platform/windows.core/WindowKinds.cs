namespace Jarvis.Desktop.Core;

/// <summary>Tells Jarvis what kind of window it is where other rules count, so that it needs to know no app of Windows.</summary>
public sealed class WindowKinds(IBrowserList browsers)
{
    private const string Terminal = "terminal";
    private const string Browser = "browser";
    private const string Drawing = "drawing";

    /// <summary>The window of any program without one of its own, and that of Windows Terminal.</summary>
    private static readonly HashSet<string> TerminalClasses = ["ConsoleWindowClass", "CASCADIA_HOSTING_WINDOW_CLASS"];

    /// <summary>Apps that Windows can't tell the kind of.</summary>
    private static readonly Dictionary<string, string> KnownApps = new(StringComparer.OrdinalIgnoreCase)
    {
        ["WindowsTerminal"] = Terminal, ["cmd"] = Terminal, ["powershell"] = Terminal, ["pwsh"] = Terminal, ["conhost"] = Terminal,
        ["OpenConsole"] = Terminal, ["wsl"] = Terminal, ["mintty"] = Terminal, ["alacritty"] = Terminal, ["wezterm-gui"] = Terminal,
        ["chrome"] = Browser, ["msedge"] = Browser, ["firefox"] = Browser, ["brave"] = Browser, ["opera"] = Browser,
        ["vivaldi"] = Browser, ["arc"] = Browser,
        ["mspaint"] = Drawing, ["paintdotnet"] = Drawing, ["pinta"] = Drawing, ["krita"] = Drawing, ["excalidraw"] = Drawing,
        ["draw.io"] = Drawing,
    };

    private readonly Lazy<HashSet<string>> installedBrowsers = new(() =>
        browsers.Commands().Select(ProgramIn).Where(program => program.Length > 0).ToHashSet(StringComparer.OrdinalIgnoreCase));

    /// <summary>Nothing for a window that is like any other.</summary>
    public string? Of(string app, string windowClass)
    {
        if (TerminalClasses.Contains(windowClass))
        {
            return Terminal;
        }
        return KnownApps.TryGetValue(app, out var kind) ? kind : installedBrowsers.Value.Contains(app) ? Browser : null;
    }

    /// <summary>The name of the program that a command line starts.</summary>
    private static string ProgramIn(string commandLine)
    {
        var path = commandLine.StartsWith('"') ? commandLine[1..].Split('"')[0] : commandLine.Split(".exe", 2, StringSplitOptions.None)[0];
        var name = path[(path.LastIndexOf('\\') + 1)..];
        return name.EndsWith(".exe", StringComparison.OrdinalIgnoreCase) ? name[..^4] : name;
    }
}
