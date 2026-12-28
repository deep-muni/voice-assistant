using Microsoft.Win32;

namespace Jarvis.Desktop;

/// <summary>Tells Jarvis what kind of window it is where other rules count, so that it needs to know no app of Windows.</summary>
internal static class WindowKinds
{
    private const string Terminal = "terminal";
    private const string Browser = "browser";
    private const string Drawing = "drawing";

    /// <summary>Every browser that is installed for all users tells Windows about itself here.</summary>
    private const string BrowserList = @"SOFTWARE\Clients\StartMenuInternet";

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

    private static readonly Lazy<HashSet<string>> InstalledBrowsers = new(FindBrowsers);

    /// <summary>Nothing for a window that is like any other.</summary>
    public static string? Of(string app, string windowClass)
    {
        if (TerminalClasses.Contains(windowClass))
        {
            return Terminal;
        }
        return KnownApps.TryGetValue(app, out var kind) ? kind : InstalledBrowsers.Value.Contains(app) ? Browser : null;
    }

    private static HashSet<string> FindBrowsers()
    {
        var found = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
        foreach (var root in new[] { Registry.LocalMachine, Registry.CurrentUser })
        {
            using var list = root.OpenSubKey(BrowserList);
            foreach (var name in list?.GetSubKeyNames() ?? [])
            {
                using var command = list!.OpenSubKey(name + @"\shell\open\command");
                if (command?.GetValue(null) is string line && ProgramIn(line) is { Length: > 0 } program)
                {
                    found.Add(program);
                }
            }
        }
        return found;
    }

    /// <summary>The name of the program that a command line starts.</summary>
    internal static string ProgramIn(string commandLine)
    {
        var path = commandLine.StartsWith('"') ? commandLine[1..].Split('"')[0] : commandLine.Split(".exe", 2, StringSplitOptions.None)[0];
        var name = path[(path.LastIndexOf('\\') + 1)..];
        return name.EndsWith(".exe", StringComparison.OrdinalIgnoreCase) ? name[..^4] : name;
    }
}
