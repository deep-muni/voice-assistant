using System.Globalization;

namespace Jarvis.Desktop.Core;

/// <summary>What belongs to the computer and not to one window: web addresses, desktops, the wallpaper, volume and microphone.</summary>
public sealed class Surroundings(IWebBrowser browser, IDesktopList desktops, Keyboard keyboard, IClock clock, IWallpapers wallpapers, IVolume volume, IMicrophoneLog microphone)
{
    private const float VolumeStep = 0.1f;
    private static readonly TimeSpan EachDesktop = TimeSpan.FromMilliseconds(120);
    private static readonly string[] Pictures = [".jpg", ".jpeg", ".png", ".bmp"];

    /// <summary>Only secure web addresses are let through, because Windows would also run a file or a program.</summary>
    public void Browse(string address)
    {
        if (!Uri.TryCreate(address, UriKind.Absolute, out var parsed) || parsed.Scheme != Uri.UriSchemeHttps)
        {
            throw new DesktopException("That is not a secure web address.");
        }
        browser.Open(parsed);
    }

    /// <summary>Takes "next", "previous" or a number, counted from 1. Windows only offers a shortcut to the desktop beside this one, so a number is reached step by step.</summary>
    public void GoToDesktop(string which)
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
            keyboard.Press(steps > 0 ? "win+ctrl+right" : "win+ctrl+left");
            clock.Wait(EachDesktop);
        }
    }

    private int StepsTo(int number)
    {
        if (desktops.Read() is not { Current: >= 0 } place)
        {
            throw new DesktopException("Windows does not say which desktops there are.");
        }
        if (number < 1 || number > place.Count)
        {
            throw new DesktopException(place.Count == 1 ? "There is only one desktop." : $"There are only {place.Count} desktops.");
        }
        return number - 1 - place.Current;
    }

    public void ChangeWallpaper()
    {
        var current = wallpapers.Current();
        var others = wallpapers.Files()
            .Where(file => Pictures.Contains(Path.GetExtension(file).ToLowerInvariant()) && !file.Equals(current, StringComparison.OrdinalIgnoreCase))
            .ToArray();
        if (others.Length == 0)
        {
            throw new DesktopException("I found no other wallpaper.");
        }
        if (!wallpapers.Use(others[Random.Shared.Next(others.Length)]))
        {
            throw new DesktopException("Windows did not let me change the wallpaper.");
        }
    }

    /// <summary>Returns the volume afterwards, as a percentage.</summary>
    public int ChangeVolume(string change)
    {
        switch (change)
        {
            case "up": volume.Level = Math.Min(1f, volume.Level + VolumeStep); break;
            case "down": volume.Level = Math.Max(0f, volume.Level - VolumeStep); break;
            case "mute": volume.Mute(true); break;
            case "unmute": volume.Mute(false); break;
            case "": break;
            case var exact when byte.TryParse(exact, out var percent) && percent <= 100:
                volume.Level = percent / 100f;
                volume.Mute(false);
                break;
            default: throw new DesktopException($"I can't turn the volume '{change}'.");
        }
        return (int)Math.Round(volume.Level * 100);
    }

    /// <summary>The apps that use the microphone right now. Desktop apps are known by their path, with # for \.</summary>
    public IReadOnlyList<string> MicrophoneUsers()
    {
        var log = microphone.Read() ?? throw new DesktopException("Windows does not say which apps use the microphone.");
        return [.. log.Where(use => use.StoppedAt == 0).Select(use => use.App[(use.App.LastIndexOf('#') + 1)..])];
    }
}
