using System.Runtime.InteropServices;
using Windows.Win32.Foundation;
using Windows.Win32.UI.Accessibility;
using static Windows.Win32.UI.Accessibility.UIA_CONTROLTYPE_ID;
using static Windows.Win32.UI.Accessibility.UIA_PROPERTY_ID;

namespace Jarvis.Desktop;

/// <summary>Reads what is in a window and works with it, through the interface Windows has for screen readers.</summary>
internal static class Screen
{
    private const int MostElements = 220, LongestName = 160, LongestValue = 1500, MostKnown = 5000, MostTexts = 6000, LongestChecked = 50000;
    private const uint PatienceWithApps = 4000;
    private const double LargePart = 0.08;
    /// <summary>Places inside something are given in hundredths of a percent.</summary>
    private const int Whole = 10000;
    private const string NotInside = "Those are not points inside it.";
    private const string TerminalClass = "TermControl";
    private const int LongestShown = 4000;
    private const string Gone = "That is no longer there. Read the window again.";

    private static readonly UIA_PROPERTY_ID[] Wanted =
    [
        UIA_RuntimeIdPropertyId, UIA_NamePropertyId, UIA_ControlTypePropertyId, UIA_IsEnabledPropertyId, UIA_IsPasswordPropertyId,
        UIA_BoundingRectanglePropertyId, UIA_ValueValuePropertyId, UIA_HasKeyboardFocusPropertyId, UIA_ToggleToggleStatePropertyId,
        UIA_SelectionItemIsSelectedPropertyId, UIA_HelpTextPropertyId, UIA_ClassNamePropertyId,
    ];

    private static readonly Dictionary<UIA_CONTROLTYPE_ID, string> Kinds = new()
    {
        [UIA_ButtonControlTypeId] = "button", [UIA_SplitButtonControlTypeId] = "button", [UIA_HyperlinkControlTypeId] = "link",
        [UIA_EditControlTypeId] = "field", [UIA_ComboBoxControlTypeId] = "choice", [UIA_CheckBoxControlTypeId] = "checkbox",
        [UIA_RadioButtonControlTypeId] = "option", [UIA_TabItemControlTypeId] = "tab", [UIA_ListItemControlTypeId] = "item",
        [UIA_TreeItemControlTypeId] = "tree item", [UIA_DataItemControlTypeId] = "row", [UIA_MenuItemControlTypeId] = "menu item",
        [UIA_SliderControlTypeId] = "slider", [UIA_TextControlTypeId] = "text", [UIA_DocumentControlTypeId] = "document",
        [UIA_ImageControlTypeId] = "image", [UIA_StatusBarControlTypeId] = "text", [UIA_HeaderItemControlTypeId] = "column",
    };

    /// <summary>Containers only count when they are large and empty inside, such as the canvas of a drawing app.</summary>
    private static readonly HashSet<UIA_CONTROLTYPE_ID> Containers = [UIA_PaneControlTypeId, UIA_CustomControlTypeId, UIA_GroupControlTypeId, UIA_ImageControlTypeId];

    private static readonly IUIAutomation2 Automation = Connect();
    private static readonly Dictionary<string, int> Numbers = [];
    private static readonly Dictionary<int, Found> Known = [];
    private static int lastNumber;

    private sealed record Found(IUIAutomationElement Element, nint Window, string Name);

    /// <summary>An element keeps its number for as long as it exists, so a plan made from one reading stays valid.</summary>
    public static IReadOnlyList<ElementInfo> Read(nint window)
    {
        OpenWindows.MustExist(window);
        var request = Automation.CreateCacheRequest();
        foreach (var property in Wanted)
        {
            request.AddProperty(property);
        }
        var visible = Automation.CreateAndCondition(Automation.ControlViewCondition, Automation.CreatePropertyCondition(UIA_IsOffscreenPropertyId, false));
        var read = new List<ElementInfo>();
        if (Known.Count > MostKnown)
        {
            Known.Clear();
            Numbers.Clear();
        }
        foreach (var part in OpenWindows.WithItsDialogs(window))
        {
            var all = Automation.ElementFromHandle((HWND)part).FindAllBuildCache(TreeScope.TreeScope_Descendants, visible, request);
            var whole = OpenWindows.Size(part);
            for (var i = 0; i < all.Length && read.Count < MostElements; i++)
            {
                if (Describe(all.GetElement(i), window, whole) is { } element && !Repeats(element, read))
                {
                    read.Add(element);
                }
            }
        }
        return read;
    }

    /// <summary>All texts that can be seen in a window, however many, so that none of them is overlooked before a picture is shown to anyone.</summary>
    public static IEnumerable<TextPlace> Texts(nint window)
    {
        var request = Automation.CreateCacheRequest();
        foreach (var property in (ReadOnlySpan<UIA_PROPERTY_ID>)[UIA_NamePropertyId, UIA_ValueValuePropertyId, UIA_IsPasswordPropertyId, UIA_BoundingRectanglePropertyId])
        {
            request.AddProperty(property);
        }
        var visible = Automation.CreatePropertyCondition(UIA_IsOffscreenPropertyId, false);
        var all = Automation.ElementFromHandle((HWND)window).FindAllBuildCache(TreeScope.TreeScope_Descendants, visible, request);
        if (all.Length > MostTexts)
        {
            throw new DesktopException("There is too much in that window to check a picture of it for secrets.");
        }
        for (var i = 0; i < all.Length; i++)
        {
            var element = all.GetElement(i);
            var isPassword = Cached<bool>(element, UIA_IsPasswordPropertyId);
            var text = isPassword ? "" : $"{Text(element, UIA_NamePropertyId)}\n{Text(element, UIA_ValueValuePropertyId)}".Trim();
            var area = Cached<double[]>(element, UIA_BoundingRectanglePropertyId);
            if (area is not null && (isPassword || text.Length > 0))
            {
                var isTooLong = text.Length > LongestChecked;
                yield return new TextPlace(isTooLong ? "" : text, isPassword || isTooLong, (int)area[0], (int)area[1], (int)Math.Ceiling(area[0] + area[2]), (int)Math.Ceiling(area[1] + area[3]));
            }
        }
    }

    /// <summary>Clicks what the user or the model saw. When its name has changed since, nothing is clicked.</summary>
    /// <summary>A place is one point inside the element; without one, its middle is clicked.</summary>
    public static void Click(nint window, int number, string expected, string how, IReadOnlyList<int> place)
    {
        if (place.Count is not (0 or 2) || !AreInside(place))
        {
            throw new DesktopException(NotInside);
        }
        var target = Find(window, number, expected);
        if (!target.Element.CurrentIsEnabled)
        {
            throw new DesktopException("That can't be pressed at the moment.");
        }
        OpenWindows.BringToFront(window);
        var isPlain = how.Length == 0 && place.Count == 0;
        if (isPlain && target.Element.CurrentControlType is UIA_ButtonControlTypeId or UIA_HyperlinkControlTypeId or UIA_MenuItemControlTypeId or UIA_SplitButtonControlTypeId && Invoke(target.Element))
        {
            return;
        }
        var area = Place(target.Element);
        var spot = Inside(area, place.Count == 0 ? [Whole / 2, Whole / 2] : [.. place]);
        Mouse.Click(window, spot.X, spot.Y, how);
    }

    public static void Type(nint window, int number, string expected, string text, bool isTerminal)
    {
        OpenWindows.BringToFront(window);
        if (number != 0)
        {
            var target = Find(window, number, expected);
            RefusePassword(target.Element);
            target.Element.SetFocus();
        }
        MayGetKeys(window, isTerminal);
        Keyboard.Type(text);
    }

    public static void Press(nint window, string keys, bool isTerminal)
    {
        OpenWindows.BringToFront(window);
        MayGetKeys(window, isTerminal);
        Keyboard.Press(keys);
    }

    /// <summary>Points come in pairs, in hundredths of a percent of the element's width and height.</summary>
    public static bool Draw(nint window, int number, string expected, IReadOnlyList<int> points)
    {
        if (points.Count < 4 || points.Count % 2 != 0 || !AreInside(points))
        {
            throw new DesktopException(NotInside);
        }
        var target = Find(window, number, expected);
        OpenWindows.BringToFront(window);
        var area = Place(target.Element);
        return Pen.Draw(window, [.. points.Chunk(2).Select(point => Inside(area, point))]);
    }

    private static bool AreInside(IEnumerable<int> places) => places.All(place => place is >= 0 and <= Whole);

    private static Point Inside(Area area, int[] place) => new(
        area.Left + ((area.Right - 1 - area.Left) * place[0] / Whole),
        area.Top + ((area.Bottom - 1 - area.Top) * place[1] / Whole));

    public static void Scroll(nint window, int number, string direction)
    {
        OpenWindows.BringToFront(window);
        var area = number == 0 ? OpenWindows.Size(window) : Place(Find(window, number, null).Element);
        Mouse.Scroll(window, (area.Left + area.Right) / 2, (area.Top + area.Bottom) / 2, direction);
    }

    private static IUIAutomation2 Connect()
    {
        var automation = (IUIAutomation2)new CUIAutomation8();
        automation.ConnectionTimeout = PatienceWithApps;
        automation.TransactionTimeout = PatienceWithApps;
        return automation;
    }

    private static Found Find(nint window, int number, string? expected)
    {
        if (!Known.TryGetValue(number, out var found) || found.Window != window)
        {
            throw new DesktopException(Gone);
        }
        try
        {
            if (expected is not null && Short(NameOf(found.Element), LongestName) != found.Name || expected is not null && expected != found.Name)
            {
                throw new DesktopException("It changed in the meantime. Read the window again.");
            }
        }
        catch (COMException)
        {
            throw new DesktopException(Gone);
        }
        return found;
    }

    /// <summary>Many things in a window have no name.</summary>
    private static string NameOf(IUIAutomationElement element) => element.GetCurrentPropertyValue(UIA_NamePropertyId) as string ?? "";

    private static bool Invoke(IUIAutomationElement element)
    {
        try
        {
            if (element.GetCurrentPattern(UIA_PATTERN_ID.UIA_InvokePatternId) is IUIAutomationInvokePattern button)
            {
                button.Invoke();
                return true;
            }
        }
        catch (COMException error) when (error.HResult == TimedOut)
        {
            // The app opened a dialog, and only answers once that is closed.
            return true;
        }
        catch (COMException)
        {
            // Some apps offer this without supporting it. The mouse still works there.
        }
        return false;
    }

    private const int TimedOut = unchecked((int)0x80131505);

    /// <summary>Fails closed: when Windows does not say where the keys would go, none are sent.</summary>
    private static void MayGetKeys(nint window, bool isTerminal)
    {
        IUIAutomationElement focused;
        try
        {
            focused = Automation.GetFocusedElement();
            RefusePassword(focused);
        }
        catch (COMException)
        {
            throw new DesktopException("I can't tell where the text would go.");
        }
        if (!isTerminal && (focused.CurrentClassName.ToString() == TerminalClass || NameOf(focused).Contains("terminal", StringComparison.OrdinalIgnoreCase)))
        {
            throw new DesktopException("That is a terminal. Read the window again before typing there.");
        }
        OpenWindows.MustBeInFront(window);
    }

    private static void RefusePassword(IUIAutomationElement element)
    {
        if (element.CurrentIsPassword)
        {
            throw new DesktopException("I never type in password fields.");
        }
    }

    private static Area Place(IUIAutomationElement element)
    {
        var area = element.CurrentBoundingRectangle;
        return area.right > area.left && area.bottom > area.top
            ? new Area(area.left, area.top, area.right, area.bottom)
            : throw new DesktopException("That can't be seen at the moment.");
    }

    /// <summary>The newest lines of a terminal, or nothing when it does not tell them.</summary>
    private static string Shown(IUIAutomationElement terminal)
    {
        try
        {
            if (terminal.GetCurrentPattern(UIA_PATTERN_ID.UIA_TextPatternId) is not IUIAutomationTextPattern text)
            {
                return "";
            }
            var visible = text.GetVisibleRanges();
            var lines = Enumerable.Range(0, visible.Length).SelectMany(i => visible.GetElement(i).GetText(-1).ToString().ReplaceLineEndings("\n").Split('\n'));
            var all = string.Join('\n', lines.Select(line => line.TrimEnd())).Trim();
            return all.Length <= LongestShown ? all : all[^LongestShown..];
        }
        catch (COMException)
        {
            return "";
        }
    }

    private static ElementInfo? Describe(IUIAutomationElement element, nint window, Area whole)
    {
        var type = (UIA_CONTROLTYPE_ID)(Cached<int>(element, UIA_ControlTypePropertyId));
        var name = Short(Text(element, UIA_NamePropertyId), LongestName);
        var isPassword = Cached<bool>(element, UIA_IsPasswordPropertyId);
        var value = isPassword ? "" : Short(Text(element, UIA_ValueValuePropertyId), LongestValue);
        var area = Cached<double[]>(element, UIA_BoundingRectanglePropertyId) ?? [0, 0, 0, 0];
        var isLarge = area[2] * area[3] > LargePart * (whole.Right - whole.Left) * (whole.Bottom - whole.Top);
        if (!Kinds.TryGetValue(type, out var kind) || (type == UIA_ImageControlTypeId && isLarge))
        {
            if (!Containers.Contains(type) || !isLarge || !IsEmpty(element))
            {
                return null;
            }
            kind = "area";
            value = $"{area[2]:0} × {area[3]:0} pixels";
        }
        if (Text(element, UIA_ClassNamePropertyId) == TerminalClass || (type == UIA_EditControlTypeId && name.Contains("terminal", StringComparison.OrdinalIgnoreCase)))
        {
            kind = "terminal";
            value = Shown(element);
        }
        if (name.Length == 0 && value.Length == 0 && kind is "text" or "image")
        {
            return null;
        }
        var number = Number(element, window, name);
        return new ElementInfo(number, kind, name, value == name ? "" : value, State(element, isPassword));
    }

    private static bool IsEmpty(IUIAutomationElement element) =>
        element.FindFirst(TreeScope.TreeScope_Children, Automation.ControlViewCondition) is null;

    private static string State(IUIAutomationElement element, bool isPassword)
    {
        var states = new List<string>();
        if (!Cached<bool>(element, UIA_IsEnabledPropertyId)) states.Add("disabled");
        if (isPassword) states.Add("password");
        if (Cached<bool>(element, UIA_HasKeyboardFocusPropertyId)) states.Add("focused");
        if (Cached<bool>(element, UIA_SelectionItemIsSelectedPropertyId)) states.Add("selected");
        if (element.GetCachedPropertyValueEx(UIA_ToggleToggleStatePropertyId, true) is 1) states.Add("on");
        return string.Join(", ", states);
    }

    /// <summary>A label inside a button says the same as the button.</summary>
    private static bool Repeats(ElementInfo element, List<ElementInfo> read) =>
        element.Kind is "text" or "image" && element.Value.Length == 0 && read.Count > 0 && read.TakeLast(3).Any(earlier => earlier.Name == element.Name);

    private static int Number(IUIAutomationElement element, nint window, string name)
    {
        var id = $"{window}:{string.Join('.', Cached<int[]>(element, UIA_RuntimeIdPropertyId) ?? [])}";
        if (!Numbers.TryGetValue(id, out var number))
        {
            Numbers[id] = number = ++lastNumber;
        }
        Known[number] = new Found(element, window, name);
        return number;
    }

    private static T? Cached<T>(IUIAutomationElement element, UIA_PROPERTY_ID property) =>
        element.GetCachedPropertyValue(property) is T value ? value : default;

    private static string Text(IUIAutomationElement element, UIA_PROPERTY_ID property) => Cached<string>(element, property) ?? "";

    private static string Short(string text, int longest)
    {
        text = text.ReplaceLineEndings(" ").Trim();
        return text.Length <= longest ? text : text[..longest] + "…";
    }
}
