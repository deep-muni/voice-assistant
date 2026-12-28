using Jarvis.Desktop.Core;
using Microsoft.Win32;

namespace Jarvis.Desktop.Native;

/// <summary>The virtual desktops, from the list that the taskbar keeps.</summary>
internal sealed class DesktopList : IDesktopList
{
    private const string List = @"Software\Microsoft\Windows\CurrentVersion\Explorer\VirtualDesktops";
    private const int IdLength = 16;

    public DesktopPlace? Read()
    {
        using var list = Registry.CurrentUser.OpenSubKey(List);
        if (list?.GetValue("VirtualDesktopIDs") is not byte[] ids || list.GetValue("CurrentVirtualDesktop") is not byte[] current)
        {
            return null;
        }
        var all = ids.Chunk(IdLength).ToList();
        return new DesktopPlace(all.FindIndex(id => id.AsSpan().SequenceEqual(current)), all.Count);
    }
}
