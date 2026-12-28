using System.Runtime.InteropServices;
using Windows.Win32.UI.Input.Pointer;
using Windows.Win32.UI.WindowsAndMessaging;
using static Windows.Win32.UI.Input.Pointer.POINTER_FLAGS;
using Native = Windows.Win32.PInvoke;

namespace Jarvis.Desktop;

/// <summary>
/// Draws with a pen that only exists for Windows. It has its own place, so a hand on the mouse does not disturb it, and
/// apps get every point of the way, however slow they are.
/// </summary>
internal static class Pen
{
    private const int MostLooks = 6;
    private const uint HalfPressure = 512, TellsPressure = 1;
    private const double StepLength = 8, EnoughOfTheWay = 0.3;
    private const POINTER_FLAGS Near = POINTER_FLAG_INRANGE, Touching = POINTER_FLAG_INRANGE | POINTER_FLAG_INCONTACT | POINTER_FLAG_FIRSTBUTTON;
    private static readonly TimeSpan Settle = TimeSpan.FromMilliseconds(40), EachStep = TimeSpan.FromMilliseconds(5), BetweenLooks = TimeSpan.FromMilliseconds(80);

    /// <summary>Tells whether something new can be seen where the pen went. Some apps show a line a while later.</summary>
    public static bool Draw(nint window, IReadOnlyList<Point> points)
    {
        OpenWindows.MustShow(window, points[0]);
        var way = Way(points).ToList();
        var area = new Area(way.Min(place => place.X) - 1, way.Min(place => place.Y) - 1, way.Max(place => place.X) + 2, way.Max(place => place.Y) + 2);
        var before = Picture.Of(area);
        Follow(way);
        for (var look = 0; look < MostLooks; look++)
        {
            Thread.Sleep(BetweenLooks);
            var after = Picture.Of(area);
            if (way.Count(place => before.DiffersAt(place, after)) >= way.Count * EnoughOfTheWay)
            {
                return true;
            }
        }
        return false;
    }

    private static void Follow(List<Point> way)
    {
        using var pen = Native.CreateSyntheticPointerDevice_SafeHandle(POINTER_INPUT_TYPE.PT_PEN, 1, POINTER_FEEDBACK_MODE.POINTER_FEEDBACK_NONE);
        if (pen.IsInvalid)
        {
            throw new DesktopException("This Windows has no pen to draw with.");
        }
        Put(pen, way[0], Near | POINTER_FLAG_UPDATE);
        Thread.Sleep(Settle);
        Put(pen, way[0], Touching | POINTER_FLAG_DOWN);
        try
        {
            foreach (var place in way)
            {
                Thread.Sleep(EachStep);
                Put(pen, place, Touching | POINTER_FLAG_UPDATE);
            }
            Thread.Sleep(Settle);
        }
        finally
        {
            Put(pen, way[^1], Near | POINTER_FLAG_UP);
        }
        Put(pen, way[^1], POINTER_FLAG_UPDATE);
    }

    private static void Put(SafeHandle pen, Point place, POINTER_FLAGS flags)
    {
        var all = Display.AllScreens();
        var input = new POINTER_TYPE_INFO { type = POINTER_INPUT_TYPE.PT_PEN };
        input.Anonymous.penInfo = new POINTER_PEN_INFO
        {
            penMask = TellsPressure,
            pressure = flags.HasFlag(POINTER_FLAG_INCONTACT) ? HalfPressure : 0,
            pointerInfo = new POINTER_INFO
            {
                pointerType = POINTER_INPUT_TYPE.PT_PEN,
                pointerFlags = flags,
                // Counted from the top left of all screens together, which need not be that of the main one.
                ptPixelLocation = new System.Drawing.Point(place.X - all.Left, place.Y - all.Top),
            },
        };
        if (!Native.InjectSyntheticPointerInput(pen, new ReadOnlySpan<POINTER_TYPE_INFO>(in input)))
        {
            throw new DesktopException("Windows blocked the pen.");
        }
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
