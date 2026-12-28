namespace Jarvis.Desktop.Core;

/// <summary>Reads what is in a window and works with it. It never types into password fields, and into a terminal only when it was asked to.</summary>
public sealed class Screen(IScreenReader reader, OpenWindows windows, Pointer pointer, Keyboard keyboard)
{
    private const int MostElements = 220, LongestName = 160, LongestValue = 1500, MostKnown = 5000, MostTexts = 6000, LongestChecked = 50000, LongestShown = 4000;
    private const double LargePart = 0.08;
    /// <summary>Places inside something are given in hundredths of a percent.</summary>
    private const int Whole = 10000;
    private const string NotInside = "Those are not points inside it.";
    private const string TerminalClass = "TermControl";

    private static readonly Dictionary<ThingType, string> Kinds = new()
    {
        [ThingType.Button] = "button", [ThingType.Link] = "link", [ThingType.Field] = "field", [ThingType.Choice] = "choice",
        [ThingType.Checkbox] = "checkbox", [ThingType.Option] = "option", [ThingType.Tab] = "tab", [ThingType.Item] = "item",
        [ThingType.TreeItem] = "tree item", [ThingType.Row] = "row", [ThingType.MenuItem] = "menu item", [ThingType.Slider] = "slider",
        [ThingType.Text] = "text", [ThingType.Document] = "document", [ThingType.Image] = "image", [ThingType.Column] = "column",
    };

    private readonly Dictionary<string, int> numbers = [];
    private readonly Dictionary<int, Found> known = [];
    private int lastNumber;

    private sealed record Found(IThing Thing, nint Window, string Name);

    /// <summary>An element keeps its number for as long as it exists, so a plan made from one reading stays valid.</summary>
    public IReadOnlyList<ElementInfo> Read(nint window)
    {
        windows.MustExist(window);
        if (known.Count > MostKnown)
        {
            known.Clear();
            numbers.Clear();
        }
        var read = new List<ElementInfo>();
        foreach (var part in windows.WithItsDialogs(window))
        {
            var things = reader.Things(part);
            var whole = windows.Size(part);
            for (var i = 0; i < things.Count && read.Count < MostElements; i++)
            {
                if (Describe(things[i], window, whole) is { } element && !Repeats(element, read))
                {
                    read.Add(element);
                }
            }
        }
        return read;
    }

    /// <summary>All texts that can be seen in a window, however many, so that none of them is overlooked before a picture is shown to anyone.</summary>
    public IEnumerable<TextPlace> Texts(nint window)
    {
        var all = reader.Texts(window);
        if (all.Count > MostTexts)
        {
            throw new DesktopException("There is too much in that window to check a picture of it for secrets.");
        }
        foreach (var thing in all)
        {
            var text = thing.IsPassword ? "" : $"{thing.Name}\n{thing.Value}".Trim();
            if (thing.Place is { } area && (thing.IsPassword || text.Length > 0))
            {
                var isTooLong = text.Length > LongestChecked;
                yield return new TextPlace(isTooLong ? "" : text, thing.IsPassword || isTooLong, area.Left, area.Top, area.Right, area.Bottom);
            }
        }
    }

    /// <summary>
    /// Clicks what the user or the model saw. When its name has changed since, nothing is clicked. A place is one point
    /// inside the element; without one, its middle is clicked.
    /// </summary>
    public void Click(nint window, int number, string expected, string how, IReadOnlyList<int> place)
    {
        if (place.Count is not (0 or 2) || !AreInside(place))
        {
            throw new DesktopException(NotInside);
        }
        var thing = Find(window, number, expected);
        if (!thing.IsEnabledNow)
        {
            throw new DesktopException("That can't be pressed at the moment.");
        }
        windows.BringToFront(window);
        var isPlain = how.Length == 0 && place.Count == 0;
        if (isPlain && thing.Type is ThingType.Button or ThingType.Link or ThingType.MenuItem && thing.Press())
        {
            return;
        }
        pointer.Click(window, Inside(PlaceOf(thing), place.Count == 0 ? [Whole / 2, Whole / 2] : [.. place]), how);
    }

    public void Type(nint window, int number, string expected, string text, bool isTerminal)
    {
        windows.BringToFront(window);
        if (number != 0)
        {
            var thing = Find(window, number, expected);
            RefusePassword(thing);
            thing.Focus();
        }
        MayGetKeys(window, isTerminal);
        keyboard.Type(text);
    }

    public void Press(nint window, string keys, bool isTerminal)
    {
        windows.BringToFront(window);
        MayGetKeys(window, isTerminal);
        keyboard.Press(keys);
    }

    /// <summary>Points come in pairs, in hundredths of a percent of the element's width and height.</summary>
    public bool Draw(nint window, int number, string expected, IReadOnlyList<int> points)
    {
        if (points.Count < 4 || points.Count % 2 != 0 || !AreInside(points))
        {
            throw new DesktopException(NotInside);
        }
        var thing = Find(window, number, expected);
        windows.BringToFront(window);
        var area = PlaceOf(thing);
        return pointer.Draw(window, [.. points.Chunk(2).Select(point => Inside(area, point))]);
    }

    public void Scroll(nint window, int number, string direction)
    {
        windows.BringToFront(window);
        var area = number == 0 ? windows.Size(window) : PlaceOf(Find(window, number, null));
        pointer.Scroll(window, new Point((area.Left + area.Right) / 2, (area.Top + area.Bottom) / 2), direction);
    }

    private static Area PlaceOf(IThing thing) =>
        thing.PlaceNow is { Width: > 0, Height: > 0 } area ? area : throw new DesktopException("That can't be seen at the moment.");

    private static bool AreInside(IEnumerable<int> places) => places.All(place => place is >= 0 and <= Whole);

    private static Point Inside(Area area, int[] place) => new(
        area.Left + ((area.Width - 1) * place[0] / Whole),
        area.Top + ((area.Height - 1) * place[1] / Whole));

    /// <summary>Without an expected name, any will do.</summary>
    private IThing Find(nint window, int number, string? expected)
    {
        if (!known.TryGetValue(number, out var found) || found.Window != window)
        {
            throw new GoneException();
        }
        if (expected is not null && (expected != found.Name || Short(found.Thing.NameNow, LongestName) != found.Name))
        {
            throw new DesktopException("It changed in the meantime. Read the window again.");
        }
        return found.Thing;
    }

    /// <summary>Fails closed: when nobody says where the keys would go, none are sent.</summary>
    private void MayGetKeys(nint window, bool isTerminal)
    {
        IThing focused;
        try
        {
            focused = reader.Focused();
            RefusePassword(focused);
            if (!isTerminal && (focused.ClassNameNow == TerminalClass || IsCalledTerminal(focused.NameNow)))
            {
                throw new DesktopException("That is a terminal. Read the window again before typing there.");
            }
        }
        catch (GoneException)
        {
            throw new DesktopException("I can't tell where the text would go.");
        }
        windows.MustBeInFront(window);
    }

    private static void RefusePassword(IThing thing)
    {
        if (thing.IsPasswordNow)
        {
            throw new DesktopException("I never type in password fields.");
        }
    }

    private static bool IsCalledTerminal(string name) => name.Contains("terminal", StringComparison.OrdinalIgnoreCase);

    private ElementInfo? Describe(IThing thing, nint window, Area whole)
    {
        var name = Short(thing.Name, LongestName);
        var value = thing.IsPassword ? "" : Short(thing.Value, LongestValue);
        var area = thing.Place ?? default;
        var isLarge = (double)area.Width * area.Height > LargePart * whole.Width * whole.Height;
        if (!Kinds.TryGetValue(thing.Type, out var kind) || (thing.Type == ThingType.Image && isLarge))
        {
            // Containers only count when they are large and empty inside, such as the canvas of a drawing app.
            if (thing.Type is not (ThingType.Container or ThingType.Image) || !isLarge || !thing.IsEmpty)
            {
                return null;
            }
            kind = "area";
            value = $"{area.Width} × {area.Height} pixels";
        }
        if (thing.ClassName == TerminalClass || (thing.Type == ThingType.Field && IsCalledTerminal(name)))
        {
            kind = "terminal";
            value = Newest(thing.Shown);
        }
        if (name.Length == 0 && value.Length == 0 && kind is "text" or "image")
        {
            return null;
        }
        return new ElementInfo(Number(thing, window, name), kind, name, value == name ? "" : value, State(thing));
    }

    /// <summary>The last lines, without the empty space around them.</summary>
    private static string Newest(string shown)
    {
        var all = string.Join('\n', shown.ReplaceLineEndings("\n").Split('\n').Select(line => line.TrimEnd())).Trim();
        return all.Length <= LongestShown ? all : all[^LongestShown..];
    }

    private static string State(IThing thing)
    {
        var states = new List<string>();
        if (!thing.IsEnabled) states.Add("disabled");
        if (thing.IsPassword) states.Add("password");
        if (thing.HasFocus) states.Add("focused");
        if (thing.IsSelected) states.Add("selected");
        if (thing.IsOn) states.Add("on");
        return string.Join(", ", states);
    }

    /// <summary>A label inside a button says the same as the button.</summary>
    private static bool Repeats(ElementInfo element, List<ElementInfo> read) =>
        element.Kind is "text" or "image" && element.Value.Length == 0 && read.TakeLast(3).Any(earlier => earlier.Name == element.Name);

    private int Number(IThing thing, nint window, string name)
    {
        var id = $"{window}:{thing.Id}";
        if (!numbers.TryGetValue(id, out var number))
        {
            numbers[id] = number = ++lastNumber;
        }
        known[number] = new Found(thing, window, name);
        return number;
    }

    private static string Short(string text, int longest)
    {
        text = text.ReplaceLineEndings(" ").Trim();
        return text.Length <= longest ? text : text[..longest] + "…";
    }
}
