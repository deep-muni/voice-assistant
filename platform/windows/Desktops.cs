using System.Globalization;
using Microsoft.Win32;

namespace Jarvis.Desktop;

/// <summary>The virtual desktops. Windows only offers a shortcut to the one beside this one, so a number is reached step by step.</summary>
internal static class Desktops
{
    private const string List = @"Software\Microsoft\Windows\CurrentVersion\Explorer\VirtualDesktops";
    private const int IdLength = 16;
    private static readonly TimeSpan EachStep = TimeSpan.FromMilliseconds(120);

    /// <summary>Takes "next", "previous" or a number, counted from 1.</summary>
    public static void GoTo(string which)
    {
        var steps = which switch
        {
            "next" => 1,
            "previous" => -1,
            _ when int.TryParse(which, CultureInfo.InvariantCulture, out var number) => StepsTo(number),
            _ => throw new DesktopException($"I can't go to the '{which}' desktop."),
        };
        for (var step = 0; step < Math.Abs(steps); step++)
        {
            Keyboard.Press(steps > 0 ? "win+ctrl+right" : "win+ctrl+left");
            Thread.Sleep(EachStep);
        }
    }

    private static int StepsTo(int number)
    {
        using var list = Registry.CurrentUser.OpenSubKey(List);
        if (list?.GetValue("VirtualDesktopIDs") is not byte[] ids || list.GetValue("CurrentVirtualDesktop") is not byte[] current)
        {
            throw new DesktopException("Windows does not say which desktops there are.");
        }
        var all = ids.Chunk(IdLength).ToList();
        if (number < 1 || number > all.Count)
        {
            throw new DesktopException(all.Count == 1 ? "There is only one desktop." : $"There are only {all.Count} desktops.");
        }
        return number - 1 - all.FindIndex(id => id.AsSpan().SequenceEqual(current));
    }
}
