using System.Diagnostics;
using Jarvis.Desktop.Core;
using Microsoft.Win32;

namespace Jarvis.Desktop.Native;

/// <summary>The browser the user has chosen in Windows, and those that are installed.</summary>
internal sealed class Browsers : IWebBrowser, IBrowserList
{
    /// <summary>Every browser tells Windows about itself here.</summary>
    private const string InstalledBrowsers = @"SOFTWARE\Clients\StartMenuInternet";

    public void Open(Uri address)
    {
        using var started = Process.Start(new ProcessStartInfo(address.AbsoluteUri) { UseShellExecute = true });
    }

    public IEnumerable<string> Commands()
    {
        foreach (var root in new[] { Registry.LocalMachine, Registry.CurrentUser })
        {
            using var list = root.OpenSubKey(InstalledBrowsers);
            foreach (var name in list?.GetSubKeyNames() ?? [])
            {
                using var command = list!.OpenSubKey(name + @"\shell\open\command");
                if (command?.GetValue(null) is string line)
                {
                    yield return line;
                }
            }
        }
    }
}
