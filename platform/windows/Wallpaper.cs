using System.Runtime.InteropServices;

namespace Jarvis.Desktop;

/// <summary>The picture behind the windows.</summary>
internal static partial class Wallpaper
{
    private const uint SetWallpaper = 0x14, GetWallpaper = 0x73, SaveAndTell = 0x3;
    private const int LongestPath = 260;
    private static readonly string[] Pictures = [".jpg", ".jpeg", ".png", ".bmp"];

    /// <summary>Picks another picture, from the user's own wallpapers and those that come with Windows.</summary>
    public static void Change()
    {
        var current = Current();
        var others = Folders().Where(Directory.Exists)
            .SelectMany(folder => Directory.EnumerateFiles(folder, "*", new EnumerationOptions { RecurseSubdirectories = true, IgnoreInaccessible = true }))
            .Where(file => Pictures.Contains(Path.GetExtension(file).ToLowerInvariant()) && !file.Equals(current, StringComparison.OrdinalIgnoreCase))
            .ToArray();
        if (others.Length == 0)
        {
            throw new DesktopException("I found no other wallpaper.");
        }
        if (!SystemParametersInfoW(SetWallpaper, 0, Random.Shared.GetItems(others, 1)[0], SaveAndTell))
        {
            throw new DesktopException("Windows did not let me change the wallpaper.");
        }
    }

    private static IEnumerable<string> Folders()
    {
        yield return Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.MyPictures), "Wallpapers");
        yield return Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.Windows), "Web", "Wallpaper");
    }

    private static unsafe string Current()
    {
        var path = stackalloc char[LongestPath];
        return ReadParametersInfo(GetWallpaper, LongestPath, path, 0) ? new string(path) : "";
    }

    [LibraryImport("user32.dll", StringMarshalling = StringMarshalling.Utf16)]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool SystemParametersInfoW(uint action, uint size, string path, uint flags);
    [LibraryImport("user32.dll", EntryPoint = "SystemParametersInfoW")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static unsafe partial bool ReadParametersInfo(uint action, uint size, char* path, uint flags);
}
