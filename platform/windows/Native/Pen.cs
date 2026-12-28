using System.Runtime.InteropServices;
using Jarvis.Desktop.Core;
using Windows.Win32.UI.Input.Pointer;
using Windows.Win32.UI.WindowsAndMessaging;
using static Windows.Win32.UI.Input.Pointer.POINTER_FLAGS;
using Calls = Windows.Win32.PInvoke;

namespace Jarvis.Desktop.Native;

/// <summary>
/// Draws with a pen that only exists for Windows. It has its own place, so a hand on the mouse does not disturb it, and
/// apps get every point of the way, however slow they are.
/// </summary>
internal sealed class Pen : IPen
{
    private const uint HalfPressure = 512, TellsPressure = 1;
    private const POINTER_FLAGS Near = POINTER_FLAG_INRANGE, Touching = POINTER_FLAG_INRANGE | POINTER_FLAG_INCONTACT | POINTER_FLAG_FIRSTBUTTON;
    private static readonly TimeSpan Settle = TimeSpan.FromMilliseconds(40), EachStep = TimeSpan.FromMilliseconds(5);

    public void Follow(IReadOnlyList<Point> way)
    {
        using var pen = Calls.CreateSyntheticPointerDevice_SafeHandle(POINTER_INPUT_TYPE.PT_PEN, 1, POINTER_FEEDBACK_MODE.POINTER_FEEDBACK_NONE);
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
        if (!Calls.InjectSyntheticPointerInput(pen, new ReadOnlySpan<POINTER_TYPE_INFO>(in input)))
        {
            throw new DesktopException("Windows blocked the pen.");
        }
    }
}
