namespace Jarvis.Desktop.Core;

/// <summary>The apps in the Start menu. Listing them takes seconds, so the list is kept and read again only when asked.</summary>
public sealed class InstalledApps(IAppFolder folder)
{
    private readonly object loading = new();
    private IReadOnlyList<AppInfo> known = [];

    public IReadOnlyList<AppInfo> List(bool fresh = false)
    {
        lock (loading)
        {
            return known = fresh || known.Count == 0 ? folder.Read() : known;
        }
    }

    public void Open(string id)
    {
        if (!List().Any(app => app.Id == id))
        {
            throw new DesktopException("That app is not in the Start menu.");
        }
        folder.Start(id);
    }
}
