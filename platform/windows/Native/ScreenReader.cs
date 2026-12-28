using System.Collections;
using System.Runtime.InteropServices;
using Jarvis.Desktop.Core;
using Windows.Win32.Foundation;
using Windows.Win32.UI.Accessibility;
using static Windows.Win32.UI.Accessibility.UIA_CONTROLTYPE_ID;
using static Windows.Win32.UI.Accessibility.UIA_PROPERTY_ID;

namespace Jarvis.Desktop.Native;

/// <summary>Reads windows through the interface Windows has for screen readers.</summary>
internal sealed class ScreenReader : IScreenReader
{
    private const uint PatienceWithApps = 4000;

    private static readonly UIA_PROPERTY_ID[] AboutThings =
    [
        UIA_RuntimeIdPropertyId, UIA_NamePropertyId, UIA_ControlTypePropertyId, UIA_IsEnabledPropertyId, UIA_IsPasswordPropertyId,
        UIA_BoundingRectanglePropertyId, UIA_ValueValuePropertyId, UIA_HasKeyboardFocusPropertyId, UIA_ToggleToggleStatePropertyId,
        UIA_SelectionItemIsSelectedPropertyId, UIA_ClassNamePropertyId,
    ];

    private static readonly UIA_PROPERTY_ID[] AboutTexts = [UIA_NamePropertyId, UIA_ValueValuePropertyId, UIA_IsPasswordPropertyId, UIA_BoundingRectanglePropertyId];

    private readonly Lazy<IUIAutomation2> automation = new(Connect);

    public IReadOnlyList<IThing> Things(nint window)
    {
        var visible = automation.Value.CreatePropertyCondition(UIA_IsOffscreenPropertyId, false);
        return Find(window, automation.Value.CreateAndCondition(automation.Value.ControlViewCondition, visible), AboutThings);
    }

    public IReadOnlyList<IThing> Texts(nint window) => Find(window, automation.Value.CreatePropertyCondition(UIA_IsOffscreenPropertyId, false), AboutTexts);

    public IThing Focused()
    {
        try
        {
            return new Thing(automation.Value.GetFocusedElement(), automation.Value);
        }
        catch (COMException)
        {
            throw new GoneException();
        }
    }

    private Found Find(nint window, IUIAutomationCondition condition, UIA_PROPERTY_ID[] wanted)
    {
        var request = automation.Value.CreateCacheRequest();
        foreach (var property in wanted)
        {
            request.AddProperty(property);
        }
        return new Found(automation.Value.ElementFromHandle((HWND)window).FindAllBuildCache(TreeScope.TreeScope_Descendants, condition, request), automation.Value);
    }

    private static IUIAutomation2 Connect()
    {
        var automation = (IUIAutomation2)new CUIAutomation8();
        automation.ConnectionTimeout = PatienceWithApps;
        automation.TransactionTimeout = PatienceWithApps;
        return automation;
    }

    private sealed class Found(IUIAutomationElementArray all, IUIAutomation automation) : IReadOnlyList<IThing>
    {
        public int Count { get; } = all.Length;
        public IThing this[int index] => new Thing(all.GetElement(index), automation);
        public IEnumerator<IThing> GetEnumerator() => Enumerable.Range(0, Count).Select(index => this[index]).GetEnumerator();
        IEnumerator IEnumerable.GetEnumerator() => GetEnumerator();
    }
}

/// <summary>What was read about it at once is kept with it; the rest is asked from the app, which may be gone.</summary>
internal sealed class Thing(IUIAutomationElement element, IUIAutomation automation) : IThing
{
    private const int TimedOut = unchecked((int)0x80131505);

    private static readonly Dictionary<UIA_CONTROLTYPE_ID, ThingType> Types = new()
    {
        [UIA_ButtonControlTypeId] = ThingType.Button, [UIA_SplitButtonControlTypeId] = ThingType.Button, [UIA_HyperlinkControlTypeId] = ThingType.Link,
        [UIA_EditControlTypeId] = ThingType.Field, [UIA_ComboBoxControlTypeId] = ThingType.Choice, [UIA_CheckBoxControlTypeId] = ThingType.Checkbox,
        [UIA_RadioButtonControlTypeId] = ThingType.Option, [UIA_TabItemControlTypeId] = ThingType.Tab, [UIA_ListItemControlTypeId] = ThingType.Item,
        [UIA_TreeItemControlTypeId] = ThingType.TreeItem, [UIA_DataItemControlTypeId] = ThingType.Row, [UIA_MenuItemControlTypeId] = ThingType.MenuItem,
        [UIA_SliderControlTypeId] = ThingType.Slider, [UIA_TextControlTypeId] = ThingType.Text, [UIA_DocumentControlTypeId] = ThingType.Document,
        [UIA_ImageControlTypeId] = ThingType.Image, [UIA_StatusBarControlTypeId] = ThingType.Text, [UIA_HeaderItemControlTypeId] = ThingType.Column,
        [UIA_PaneControlTypeId] = ThingType.Container, [UIA_CustomControlTypeId] = ThingType.Container, [UIA_GroupControlTypeId] = ThingType.Container,
    };

    public string Id => string.Join('.', Read<int[]>(UIA_RuntimeIdPropertyId) ?? []);
    public ThingType Type => Types.GetValueOrDefault((UIA_CONTROLTYPE_ID)Read<int>(UIA_ControlTypePropertyId));
    public string Name => Read<string>(UIA_NamePropertyId) ?? "";
    public string Value => Read<string>(UIA_ValueValuePropertyId) ?? "";
    public string ClassName => Read<string>(UIA_ClassNamePropertyId) ?? "";
    public bool IsEnabled => Read<bool>(UIA_IsEnabledPropertyId);
    public bool IsPassword => Read<bool>(UIA_IsPasswordPropertyId);
    public bool HasFocus => Read<bool>(UIA_HasKeyboardFocusPropertyId);
    public bool IsSelected => Read<bool>(UIA_SelectionItemIsSelectedPropertyId);
    public bool IsOn => element.GetCachedPropertyValueEx(UIA_ToggleToggleStatePropertyId, true) is 1;

    public Area? Place => Read<double[]>(UIA_BoundingRectanglePropertyId) is { } area
        ? new Area((int)area[0], (int)area[1], (int)Math.Ceiling(area[0] + area[2]), (int)Math.Ceiling(area[1] + area[3]))
        : null;

    /// <summary>Many things in a window have no name.</summary>
    public string NameNow => Ask(() => element.GetCurrentPropertyValue(UIA_NamePropertyId) as string ?? "");
    public string ClassNameNow => Ask(() => element.CurrentClassName.ToString());
    public bool IsEnabledNow => Ask(() => (bool)element.CurrentIsEnabled);
    public bool IsPasswordNow => Ask(() => (bool)element.CurrentIsPassword);
    public bool IsEmpty => Ask(() => element.FindFirst(TreeScope.TreeScope_Children, automation.ControlViewCondition) is null);

    public Area PlaceNow => Ask(() =>
    {
        var area = element.CurrentBoundingRectangle;
        return new Area(area.left, area.top, area.right, area.bottom);
    });

    public string Shown
    {
        get
        {
            try
            {
                if (element.GetCurrentPattern(UIA_PATTERN_ID.UIA_TextPatternId) is not IUIAutomationTextPattern text)
                {
                    return "";
                }
                var visible = text.GetVisibleRanges();
                return string.Join('\n', Enumerable.Range(0, visible.Length).Select(i => visible.GetElement(i).GetText(-1).ToString()));
            }
            catch (COMException)
            {
                return "";
            }
        }
    }

    public bool Press()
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

    public void Focus() => Ask(() =>
    {
        element.SetFocus();
        return true;
    });

    private T? Read<T>(UIA_PROPERTY_ID property) => element.GetCachedPropertyValue(property) is T value ? value : default;

    private static T Ask<T>(Func<T> question)
    {
        try
        {
            return question();
        }
        catch (COMException)
        {
            throw new GoneException();
        }
    }
}
