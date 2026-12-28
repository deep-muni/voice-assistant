namespace Jarvis.Desktop.Core;

/// <summary>Clicks, scrolls and draws, but only where the window can be seen.</summary>
public sealed class Pointer(IMouse mouse, IPen pen, ICamera camera, OpenWindows windows, IClock clock)
{
    private const int Notches = 5, MostLooks = 6;
    private const double StepLength = 8, EnoughOfTheWay = 0.3;
    private static readonly TimeSpan BetweenLooks = TimeSpan.FromMilliseconds(80);

    public void Click(nint window, Point place, string how)
    {
        windows.MustShow(window, place);
        mouse.Do(place, how switch
        {
            "right" => [MouseMove.RightDown, MouseMove.RightUp],
            "double" => [MouseMove.LeftDown, MouseMove.LeftUp, MouseMove.LeftDown, MouseMove.LeftUp],
            _ => [MouseMove.LeftDown, MouseMove.LeftUp],
        });
    }

    public void Scroll(nint window, Point place, string direction)
    {
        var notches = direction switch
        {
            "up" => Notches,
            "down" => -Notches,
            _ => throw new DesktopException($"I can't scroll '{direction}'."),
        };
        windows.MustShow(window, place);
        mouse.Turn(place, notches);
    }

    /// <summary>Tells whether something new can be seen where the pen went. Some apps show a line a while later.</summary>
    public bool Draw(nint window, IReadOnlyList<Point> points)
    {
        windows.MustShow(window, points[0]);
        var way = Way(points).ToList();
        var area = new Area(way.Min(place => place.X) - 1, way.Min(place => place.Y) - 1, way.Max(place => place.X) + 2, way.Max(place => place.Y) + 2);
        var before = camera.Of(area);
        pen.Follow(way);
        for (var look = 0; look < MostLooks; look++)
        {
            clock.Wait(BetweenLooks);
            var after = camera.Of(area);
            if (way.Count(place => before.DiffersAt(place, after)) >= way.Count * EnoughOfTheWay)
            {
                return true;
            }
        }
        return false;
    }

    /// <summary>The places the pen goes through, close enough together for a smooth line.</summary>
    private static IEnumerable<Point> Way(IReadOnlyList<Point> points)
    {
        yield return points[0];
        foreach (var (from, to) in points.Zip(points.Skip(1)))
        {
            var steps = Math.Max(1, (int)(Math.Sqrt(Math.Pow(to.X - from.X, 2) + Math.Pow(to.Y - from.Y, 2)) / StepLength));
            for (var step = 1; step <= steps; step++)
            {
                yield return new Point(from.X + ((to.X - from.X) * step / steps), from.Y + ((to.Y - from.Y) * step / steps));
            }
        }
    }
}
