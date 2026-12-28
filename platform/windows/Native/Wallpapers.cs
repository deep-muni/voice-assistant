using System.Runtime.InteropServices;
using Jarvis.Desktop.Core;

namespace Jarvis.Desktop.Native;

/// <summary>The picture behind the windows.</summary>
internal sealed partial class Wallpapers : IWallpapers
{
    private const uint SetWallpaper = 0x14, GetWallpaper = 0x73, SaveAndTell = 0x3;
    private const int LongestPath = 260;

    /// <summary>The user's own wallpapers and those that come with Windows.</summary>
    public IEnumerable<string> Files() => Folders().Where(Directory.Exists)
        .SelectMany(folder => Directory.EnumerateFiles(folder, "*", new EnumerationOptions { RecurseSubdirectories = true, IgnoreInaccessible = true }));

    public bool Use(string file) => SystemParametersInfoW(SetWallpaper, 0, file, SaveAndTell);

    private static IEnumerable<string> Folders()
    {
        yield return Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.MyPictures), "Wallpapers");
        yield return Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.Windows), "Web", "Wallpaper");
    }

    public unsafe string Current()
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
