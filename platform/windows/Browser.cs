using System.Diagnostics;

namespace Jarvis.Desktop;

/// <summary>The browser the user has chosen in Windows.</summary>
internal static class Browser
{
    /// <summary>Windows would run any file or program it is given here, so only secure web addresses are let through.</summary>
    public static void Open(string address)
    {
        if (!Uri.TryCreate(address, UriKind.Absolute, out var parsed) || parsed.Scheme != Uri.UriSchemeHttps)
        {
            throw new DesktopException("That is not a secure web address.");
        }
        using var started = Process.Start(new ProcessStartInfo(parsed.AbsoluteUri) { UseShellExecute = true });
    }
}
