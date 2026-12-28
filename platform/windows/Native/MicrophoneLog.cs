using Jarvis.Desktop.Core;
using Microsoft.Win32;

namespace Jarvis.Desktop.Native;

/// <summary>Which apps used the microphone, from the list Windows keeps for its privacy settings.</summary>
internal sealed class MicrophoneLog : IMicrophoneLog
{
    private const string PrivacyList = @"Software\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\microphone";
    private const string DesktopApps = "NonPackaged";

    public IReadOnlyList<MicrophoneUse>? Read()
    {
        using var list = Registry.CurrentUser.OpenSubKey(PrivacyList);
        if (list is null)
        {
            return null;
        }
        using var desktopApps = list.OpenSubKey(DesktopApps);
        return [.. In(list), .. desktopApps is null ? [] : In(desktopApps)];
    }

    private static IEnumerable<MicrophoneUse> In(RegistryKey apps)
    {
        foreach (var name in apps.GetSubKeyNames())
        {
            using var app = apps.OpenSubKey(name);
            if (app?.GetValue("LastUsedTimeStop") is long stopped)
            {
                yield return new MicrophoneUse(name, stopped);
            }
        }
    }
}
