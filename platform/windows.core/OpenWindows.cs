namespace Jarvis.Desktop.Core;

/// <summary>The windows a person would see in the taskbar.</summary>
public sealed class OpenWindows(IWindowSystem system, WindowKinds kinds, Keyboard keyboard, IClock clock)
{
    private const string InsideOfStoreApp = "Windows.UI.Core.CoreWindow";
    private const string Closed = "That window is no longer open.";
    private static readonly TimeSpan FrontWait = TimeSpan.FromMilliseconds(600), EachLook = TimeSpan.FromMilliseconds(20);

    public IReadOnlyList<WindowInfo> List()
    {
        var front = system.Front;
        return [.. system.All().Where(IsInTaskbar).Select(window => Describe(window, front))];
    }

    public void BringToFront(nint window)
    {
        MustExist(window);
        if (system.IsFolded(window))
        {
            system.Show(window, Showing.Restored);
        }
        system.Activate(ToAnswer(window));
        if (!IsInFront(window))
        {
            // Windows only lets the program that got the last key press change the front window.
            keyboard.TapUnusedKey();
            system.Activate(ToAnswer(window));
        }
        if (!IsInFront(window))
        {
            // Windows also puts a window in front when it is unfolded from the taskbar.
            var whole = system.IsFull(window) ? Showing.Full : Showing.Restored;
            system.Show(window, Showing.Folded);
            system.Show(window, whole);
            system.Activate(ToAnswer(window));
        }
        if (!IsInFront(window))
        {
            throw new DesktopException("Windows did not let me bring that window to the front.");
        }
    }

    /// <summary>The open dialog of a window, or the window itself. A dialog that is not active can ignore its own buttons.</summary>
    private nint ToAnswer(nint window)
    {
        var dialog = system.ActiveDialog(window);
        return system.IsVisible(dialog) ? dialog : window;
    }

    public void Close(nint window)
    {
        MustExist(window);
        if (!system.AskToClose(window))
        {
            throw new DesktopException("Windows did not let me close that window.");
        }
    }

    public void Arrange(nint window, string place)
    {
        MustExist(window);
        switch (place)
        {
            case "maximise": system.Show(window, Showing.Full); break;
            case "minimise": system.Show(window, Showing.Folded); break;
            case "left": FillHalf(window, leftHalf: true); break;
            case "right": FillHalf(window, leftHalf: false); break;
            default: throw new DesktopException($"I can't put a window '{place}'.");
        }
    }

    private void FillHalf(nint window, bool leftHalf)
    {
        system.Show(window, Showing.Restored);
        var area = system.WorkArea(window) ?? throw new DesktopException("I could not find the screen that window is on.");
        var half = area.Width / 2;
        var target = leftHalf ? area with { Right = area.Left + half } : area with { Left = area.Left + half };

        // A window is a little larger than it looks; without this there is a gap around it.
        var full = Size(window);
        var visible = system.Seen(window) ?? full;
        var outline = new Area(
            target.Left - (visible.Left - full.Left), target.Top - (visible.Top - full.Top),
            target.Right + (full.Right - visible.Right), target.Bottom + (full.Bottom - visible.Bottom));
        if (!system.Place(window, outline))
        {
            throw new DesktopException("Windows did not let me move that window.");
        }
    }

    private bool IsInFront(nint window)
    {
        for (var start = clock.Now; !Belongs(system.Front, window) && clock.Now - start < FrontWait;)
        {
            clock.Wait(EachLook);
        }
        return Belongs(system.Front, window);
    }

    /// <summary>A dialog or menu belongs to the window it was opened from.</summary>
    private bool Belongs(nint part, nint window) => part == window || system.Root(part) == window || system.RootOwner(part) == window;

    public void MustBeInFront(nint window)
    {
        if (!Belongs(system.Front, window))
        {
            throw new DesktopException("Another window came to the front.");
        }
    }

    /// <summary>Its open dialogs and menus first, because those are what the user has to deal with.</summary>
    public IReadOnlyList<nint> WithItsDialogs(nint window) =>
        [.. system.All().Where(part => part != window && system.IsVisible(part) && !system.IsHidden(part) && system.RootOwner(part) == window), window];

    public Area Size(nint window) => system.Outline(window) ?? throw new DesktopException(Closed);

    /// <summary>Fails when another window covers the place.</summary>
    public void MustShow(nint window, Point place)
    {
        if (!Belongs(system.At(place), window))
        {
            throw new DesktopException("Another window covers that place.");
        }
    }

    public void MustExist(nint window)
    {
        if (!system.Exists(window))
        {
            throw new DesktopException(Closed);
        }
    }

    private bool IsInTaskbar(nint window) =>
        system.IsVisible(window)
        && system.Owner(window) == 0
        && !system.IsTool(window)
        && !system.IsHidden(window)
        && system.ClassName(window) != InsideOfStoreApp
        && system.Title(window).Length > 0;

    private WindowInfo Describe(nint window, nint front)
    {
        var app = system.App(window);
        return new WindowInfo(window, system.Title(window), app, kinds.Of(app, system.ClassName(window)), Belongs(front, window), system.IsFolded(window));
    }
}
