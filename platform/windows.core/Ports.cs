namespace Jarvis.Desktop.Core;

/// <summary>Everything the rules need from the computer. The Native folder of ../windows connects each to Windows, and the tests stand in for them.</summary>
public sealed record Ports(
    IWindowSystem Windows, IScreenReader Reader, IKeys Keys, IMouse Mouse, IPen Pen, ICamera Camera, ILetterReader Letters, IAppFolder Apps, IWebBrowser Browser,
    IBrowserList Browsers, IDesktopList Desktops, IWallpapers Wallpapers, IVolume Volume, IMicrophoneLog Microphone, ISpeakerRecorder Speakers, IClock Clock,
    IMediaPlayers Players);

public enum Showing
{
    Restored,
    Full,
    Folded,
}

/// <summary>The windows as the system knows them, each by its number. A window can go away at any moment.</summary>
public interface IWindowSystem
{
    /// <summary>All of them, also those that nobody sees.</summary>
    IReadOnlyList<nint> All();
    nint Front { get; }
    nint At(Point place);

    bool Exists(nint window);
    bool IsVisible(nint window);

    /// <summary>Some windows say they are visible and are not. Those on other desktops do not count as hidden.</summary>
    bool IsHidden(nint window);
    bool IsFolded(nint window);
    bool IsFull(nint window);
    bool IsTool(nint window);

    /// <summary>The window it was opened from, or 0.</summary>
    nint Owner(nint window);

    /// <summary>The window that a part of it belongs to.</summary>
    nint Root(nint part);

    /// <summary>The first in the row of windows that were opened from one another.</summary>
    nint RootOwner(nint part);

    /// <summary>The dialog that waits for an answer, or the window itself.</summary>
    nint ActiveDialog(nint window);

    string Title(nint window);
    string ClassName(nint window);

    /// <summary>The name of the program it belongs to, or nothing.</summary>
    string App(nint window);

    Area? Outline(nint window);

    /// <summary>What can be seen of it, which is a little less than its outline.</summary>
    Area? Seen(nint window);

    /// <summary>The screen it is on, without the taskbar.</summary>
    Area? WorkArea(nint window);

    /// <summary>The system may refuse this without saying so.</summary>
    void Activate(nint window);
    void Show(nint window, Showing how);
    bool Place(nint window, Area outline);

    /// <summary>The same as its close button, so the app can still ask to save.</summary>
    bool AskToClose(nint window);
}

public enum ThingType
{
    Other,
    Button,
    Link,
    Field,
    Choice,
    Checkbox,
    Option,
    Tab,
    Item,
    TreeItem,
    Row,
    MenuItem,
    Slider,
    Text,
    Document,
    Image,
    Column,
    Container,
}

/// <summary>What apps tell a screen reader about the things in their windows.</summary>
public interface IScreenReader
{
    /// <summary>All that can be seen in a window. Each is only looked at when it is asked for.</summary>
    IReadOnlyList<IThing> Things(nint window);

    /// <summary>The same, with also what is only there for its looks.</summary>
    IReadOnlyList<IThing> Texts(nint window);

    /// <summary>What gets the keys that are typed. Fails with <see cref="GoneException"/> when nobody knows.</summary>
    IThing Focused();
}

/// <summary>Something in a window: first as it was when the window was read, then as it is now. The latter fails with <see cref="GoneException"/> once it is gone.</summary>
public interface IThing
{
    /// <summary>Stays the same for as long as the thing exists.</summary>
    string Id { get; }
    ThingType Type { get; }
    string Name { get; }
    string Value { get; }
    string ClassName { get; }
    bool IsEnabled { get; }
    bool IsPassword { get; }
    bool HasFocus { get; }
    bool IsSelected { get; }
    bool IsOn { get; }
    Area? Place { get; }

    string NameNow { get; }
    string ClassNameNow { get; }
    bool IsEnabledNow { get; }
    bool IsPasswordNow { get; }

    /// <summary>Empty while it can't be seen.</summary>
    Area PlaceNow { get; }

    /// <summary>Whether nothing is inside.</summary>
    bool IsEmpty { get; }

    /// <summary>The text it shows at the moment, such as the lines of a terminal, or nothing when it does not tell.</summary>
    string Shown { get; }

    /// <summary>Presses it without the mouse. Returns false when it does not offer that.</summary>
    bool Press();
    void Focus();
}

/// <summary>A key or a letter that goes down or up.</summary>
public readonly record struct KeyMove(ushort Key, char Letter, bool IsDown);

/// <summary>Passes on all of the moves together or fails.</summary>
public interface IKeys
{
    void Send(IReadOnlyList<KeyMove> moves);
}

public enum MouseMove
{
    LeftDown,
    LeftUp,
    RightDown,
    RightUp,
}

public interface IMouse
{
    /// <summary>Does all of it at one place, with nothing in between, and puts the mouse back where the user had it.</summary>
    void Do(Point place, IReadOnlyList<MouseMove> moves);

    /// <summary>Turns the wheel there in one go: up, or down when negative.</summary>
    void Turn(Point place, int notches);
}

public interface IPen
{
    /// <summary>Draws along the way, and always lifts the pen at the end.</summary>
    void Follow(IReadOnlyList<Point> way);
}

public interface ICamera
{
    Picture Of(Area area);

    /// <summary>Only this window, even where another one covers it.</summary>
    Picture Of(nint window, Area outline);
}

/// <summary>One word in a picture, counted from its top left.</summary>
public sealed record PrintedWord(string Text, double Left, double Top, double Right, double Bottom)
{
    public double Middle => (Top + Bottom) / 2;
}

/// <summary>Finds words in a picture, on this computer.</summary>
public interface ILetterReader
{
    /// <summary>The longest side a picture may have.</summary>
    int LongestSide { get; }
    IReadOnlyList<PrintedWord> Read(int[] pixels, int width, int height);
}

public interface IAppFolder
{
    /// <summary>Takes seconds.</summary>
    IReadOnlyList<AppInfo> Read();
    void Start(string id);
}

public interface IWebBrowser
{
    /// <summary>The system would run any file or program it is given here.</summary>
    void Open(Uri address);
}

public interface IBrowserList
{
    /// <summary>The command lines that start the installed browsers.</summary>
    IEnumerable<string> Commands();
}

/// <summary>Counted from 0.</summary>
public readonly record struct DesktopPlace(int Current, int Count);

public interface IDesktopList
{
    /// <summary>Nothing when the system does not tell.</summary>
    DesktopPlace? Read();
}

public interface IWallpapers
{
    string Current();

    /// <summary>All files where wallpapers are kept.</summary>
    IEnumerable<string> Files();
    bool Use(string file);
}

/// <summary>The volume of the speakers in use, from 0 to 1.</summary>
public interface IVolume
{
    float Level { get; set; }
    void Mute(bool isMuted);
}

public enum MediaChange
{
    Pause,
    Play,
    Next,
    Previous,
}

/// <summary>Something that plays music or videos, or did.</summary>
public interface IMediaPlayer
{
    bool IsPlaying { get; }

    /// <summary>False when it did not do that.</summary>
    bool Change(MediaChange how);
}

public interface IMediaPlayers
{
    /// <summary>The one used last comes first.</summary>
    IReadOnlyList<IMediaPlayer> All();
}

/// <summary>An app that used the microphone, by its name or path, and when it stopped. 0 means that it did not.</summary>
public readonly record struct MicrophoneUse(string App, long StoppedAt);

public interface IMicrophoneLog
{
    /// <summary>Nothing when the system does not tell.</summary>
    IReadOnlyList<MicrophoneUse>? Read();
}

public interface ISpeakerRecorder
{
    /// <summary>Returns at once and goes on by itself, also when other speakers are chosen.</summary>
    void Start(SoundMemory memory);
}

public interface IClock
{
    /// <summary>The time since some moment in the past.</summary>
    TimeSpan Now { get; }
    void Wait(TimeSpan time);
}
