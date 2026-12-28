namespace Jarvis.Desktop;

internal readonly record struct Point(int X, int Y);

internal readonly record struct Area(int Left, int Top, int Right, int Bottom);

/// <summary>
/// Where the orb is, in real pixels. The orb never moves by itself: the bar and the list open towards the side with more
/// room.
/// </summary>
internal readonly record struct Spot(Point Orb, bool OpensRight, bool OpensUp, double Scale, Area Screen)
{
    /// <summary>From the middle of the orb to the edges of the window next to it, in the page's pixels.</summary>
    private const int ToEdge = 52;
    private const int FromScreenEdge = 44, FromTaskbar = 60;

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

    /// <summary>The window for a page of this size.</summary>
    public Area Window(int width, int height)
    {
        var (wide, tall, edge) = ((int)Math.Ceiling(width * Scale), (int)Math.Ceiling(height * Scale), (int)(ToEdge * Scale));
        var left = OpensRight ? Orb.X - edge : Orb.X + edge - wide;
        var top = OpensUp ? Orb.Y + edge - tall : Orb.Y - edge;
        return new Area(left, top, left + wide, top + tall);
    }
}
