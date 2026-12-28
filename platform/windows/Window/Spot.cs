namespace Jarvis.Desktop;

internal readonly record struct Point(int X, int Y);

internal readonly record struct Area(int Left, int Top, int Right, int Bottom);

/// <summary>
/// Where the orb is, in real pixels. The orb never moves by itself: the bar and the list open towards the side with more
/// room.
/// </summary>
internal readonly record struct Spot(Point Orb, bool OpensRight, bool OpensUp, double Scale, Area Screen)
{
    /// <summary>The page, in its own pixels. It has room for everything on every side of the orb, which is in its middle.</summary>
    private const int PageWidth = 1000, PageHeight = 1360;
    private const int FromScreenEdge = 34, FromTaskbar = 46;

    /// <summary>The room above or below the middle of the orb, in the page's pixels.</summary>
    public int Room => (int)((OpensUp ? Orb.Y - Screen.Top : Screen.Bottom - Orb.Y) / Scale);

    /// <summary>Without a chosen place it is at the bottom, in the middle.</summary>
    public static Spot On(Area screen, double scale, Point? chosen)
    {
        var middle = new Point((screen.Left + screen.Right) / 2, (screen.Top + screen.Bottom) / 2);
        var orb = chosen ?? middle with { Y = screen.Bottom - (int)(FromTaskbar * scale) };
        var edge = (int)(FromScreenEdge * scale);
        orb = new Point(Math.Clamp(orb.X, screen.Left + edge, screen.Right - edge), Math.Clamp(orb.Y, screen.Top + edge, screen.Bottom - edge));
        return new Spot(orb, orb.X <= middle.X, orb.Y >= middle.Y, scale, screen);
    }

    /// <summary>The window keeps its size, because the page would jump each time it changed.</summary>
    public Area Window()
    {
        var (toSide, toTop) = ((int)(PageWidth / 2 * Scale), (int)(PageHeight / 2 * Scale));
        return new Area(Orb.X - toSide, Orb.Y - toTop, Orb.X + toSide, Orb.Y + toTop);
    }

    /// <summary>A part of the page in real pixels, from the corner of the window.</summary>
    public Area InWindow(Area part) => new(
        (int)Math.Floor(part.Left * Scale), (int)Math.Floor(part.Top * Scale), (int)Math.Ceiling(part.Right * Scale), (int)Math.Ceiling(part.Bottom * Scale));
}
