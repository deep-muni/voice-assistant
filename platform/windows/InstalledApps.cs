using System.Diagnostics;
using System.Runtime.InteropServices;
using System.Runtime.InteropServices.Marshalling;

namespace Jarvis.Desktop;

/// <summary>The apps in the Start menu, both classic and from the Store.</summary>
internal static partial class InstalledApps
{
    private const string Folder = "shell:AppsFolder";
    private static readonly Guid EnumerateItems = new("94f60519-2850-4924-aa5a-d15e84868039");

    private static readonly object Loading = new();
    private static IReadOnlyList<AppInfo> known = [];

    /// <summary>Windows needs seconds to list the apps, so the list is kept and read again only when asked.</summary>
    public static IReadOnlyList<AppInfo> List(bool fresh = false)
    {
        lock (Loading)
        {
            return known = fresh || known.Count == 0 ? Read() : known;
        }
    }

    private static List<AppInfo> Read()
    {
        var folderType = typeof(IShellItem).GUID;
        Marshal.ThrowExceptionForHR(SHCreateItemFromParsingName(Folder, 0, in folderType, out var folder));
        var listType = typeof(IEnumShellItems).GUID;
        folder.BindToHandler(0, in EnumerateItems, in listType, out var items);

        var apps = new List<AppInfo>();
        while (items.Next(1, out var item, out var fetched) == 0 && fetched == 1)
        {
            apps.Add(new AppInfo(Name(item, NameKind.ParentRelativeParsing), Name(item, NameKind.Normal)));
        }
        return apps;
    }

    public static void Open(string id)
    {
        if (!List().Any(app => app.Id == id))
        {
            throw new DesktopException("That app is not in the Start menu.");
        }
        using var started = Process.Start(new ProcessStartInfo($@"{Folder}\{id}") { UseShellExecute = true });
    }

    private static string Name(IShellItem item, NameKind kind)
    {
        item.GetDisplayName(kind, out var text);
        try
        {
            return Marshal.PtrToStringUni(text) ?? "";
        }
        finally
        {
            Marshal.FreeCoTaskMem(text);
        }
    }

    [LibraryImport("shell32.dll", StringMarshalling = StringMarshalling.Utf16)]
    private static partial int SHCreateItemFromParsingName(string path, nint context, in Guid type, out IShellItem item);
}

internal enum NameKind : uint
{
    Normal = 0,
    ParentRelativeParsing = 0x80018001,
}

[GeneratedComInterface, Guid("43826d1e-e718-42ee-bc55-a1e261c37bfe")]
internal partial interface IShellItem
{
    void BindToHandler(nint context, in Guid handler, in Guid type, out IEnumShellItems items);
    void GetParent(out IShellItem parent);
    void GetDisplayName(NameKind kind, out nint name);
    void GetAttributes(uint mask, out uint attributes);
    void Compare(IShellItem other, uint hint, out int order);
}

[GeneratedComInterface, Guid("70629033-e363-4a28-a567-0db78006e6d7")]
internal partial interface IEnumShellItems
{
    [PreserveSig]
    int Next(uint count, out IShellItem item, out uint fetched);
    void Skip(uint count);
    void Reset();
    void Clone(out IEnumShellItems copy);
}
