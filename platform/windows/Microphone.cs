using Microsoft.Win32;

namespace Jarvis.Desktop;

/// <summary>Which apps use the microphone right now, from the list Windows keeps for its privacy settings.</summary>
internal static class Microphone
{
    private const string PrivacyList = @"Software\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\microphone";
    private const string DesktopApps = "NonPackaged";

    public static IReadOnlyList<string> Users()
    {
        using var list = Registry.CurrentUser.OpenSubKey(PrivacyList)
            ?? throw new DesktopException("Windows does not say which apps use the microphone.");
        using var desktopApps = list.OpenSubKey(DesktopApps);
        return [.. InUse(list), .. desktopApps is null ? [] : InUse(desktopApps)];
    }

    // An app that is still recording has a start time but no end time yet. Desktop apps are named by their path, with # for \.
    private static IEnumerable<string> InUse(RegistryKey apps)
    {
        foreach (var name in apps.GetSubKeyNames())
        {
            using var app = apps.OpenSubKey(name);
            if (app?.GetValue("LastUsedTimeStop") is 0L)
            {
                yield return name[(name.LastIndexOf('#') + 1)..];
            }
        }
    }
}
