using Jarvis.Desktop.Core;

namespace Jarvis.Desktop.Tests;

/// <summary>
/// A small computer that works like a real one as far as the rules can tell, with windows, things in them, keys and a
/// clock. Tests change it, let Jarvis do something, and look at what became of it.
/// </summary>
internal sealed class PretendComputer : IWindowSystem, IScreenReader, IKeys, IMouse, IPen, ICamera, ILetterReader, IAppFolder, IWebBrowser, IBrowserList,
    IDesktopList, IWallpapers, IVolume, IMicrophoneLog, ISpeakerRecorder, IClock, IMediaPlayers
{
    private static readonly Area Monitor = new(0, 0, 1000, 760);
    private Dictionary<Point, int> ink = [];

    public PretendComputer() => Desktop = new Core.Desktop(new Ports(this, this, this, this, this, this, this, this, this, this, this, this, this, this, this, this, this));

    public Core.Desktop Desktop { get; }

    /// <summary>The first covers the ones after it.</summary>
    public List<PretendWindow> Windows { get; } = [];
    public List<string> Pressed { get; } = [];
    public string Typed { get; private set; } = "";
    public List<(Point Place, string Moves)> Clicked { get; } = [];

    public PretendWindow Opens(nint id, string title, string app = "notepad")
    {
        var window = new PretendWindow(id) { Title = title, App = app };
        Windows.Insert(0, window);
        return window;
    }

    private PretendWindow? Known(nint id) => Windows.Find(window => window.Id == id);

    // Windows
    public IReadOnlyList<nint> All() => [.. Windows.Select(window => window.Id)];
    public nint Front => Windows.Find(window => window.IsVisible && !window.IsFolded)?.Id ?? 0;
    public nint At(Point place) => Windows.Find(window => window.IsVisible && !window.IsFolded && Holds(window.Outline, place))?.Id ?? 0;
    public bool Exists(nint window) => Known(window) is not null;
    public bool IsVisible(nint window) => Known(window) is { IsVisible: true };
    public bool IsHidden(nint window) => Known(window) is { IsHidden: true };
    public bool IsFolded(nint window) => Known(window) is { IsFolded: true };
    public bool IsFull(nint window) => Known(window) is { IsFull: true };
    public bool IsTool(nint window) => Known(window) is { IsTool: true };
    public nint Owner(nint window) => Known(window)?.Owner ?? 0;
    public nint Root(nint part) => part;
    public nint RootOwner(nint part) => Known(part) is { Owner: not 0 } dialog ? dialog.Owner : part;
    public nint ActiveDialog(nint window) => Windows.Find(dialog => dialog.Owner == window)?.Id ?? window;
    public string Title(nint window) => Known(window)?.Title ?? "";
    public string ClassName(nint window) => Known(window)?.ClassName ?? "";
    public string App(nint window) => Known(window)?.App ?? "";
    public Area? Outline(nint window) => Known(window)?.Outline;
    public Area? Seen(nint window) => Known(window) is { } known ? known.Outline with { Left = known.Outline.Left + known.Border, Right = known.Outline.Right - known.Border, Bottom = known.Outline.Bottom - known.Border } : null;
    public Area? WorkArea(nint window) => Monitor;

    /// <summary>What it takes until the system lets another window come to the front.</summary>
    public Stubbornness Refuses { get; set; }

    public void Activate(nint window)
    {
        if (Refuses == Stubbornness.None && Known(window) is { } known)
        {
            Windows.Remove(known);
            Windows.Insert(0, known);
        }
    }

    public void Show(nint window, Showing how)
    {
        var known = Known(window)!;
        if (known.IsFolded && how != Showing.Folded && Refuses <= Stubbornness.UntilFolded)
        {
            Refuses = Stubbornness.None;
        }
        (known.IsFolded, known.IsFull) = (how == Showing.Folded, how == Showing.Full);
    }

    public bool Place(nint window, Area outline)
    {
        Known(window)!.Outline = outline;
        return true;
    }

    public bool AskToClose(nint window) => Known(window) is { } known && Windows.Remove(known);

    private static bool Holds(Area area, Point place) => place.X >= area.Left && place.X < area.Right && place.Y >= area.Top && place.Y < area.Bottom;

    // What is in them
    public IReadOnlyList<IThing> Things(nint window) => Known(window)!.Things;
    public IReadOnlyList<IThing> Texts(nint window) => Known(window)!.Things;
    public IThing Focused() => Windows.SelectMany(window => window.Things).FirstOrDefault(thing => thing.HasFocus) ?? throw new GoneException();

    // Keys
    public void Send(IReadOnlyList<KeyMove> moves)
    {
        if (Refuses == Stubbornness.UntilKeyPress)
        {
            Refuses = Stubbornness.None;
        }
        foreach (var move in moves)
        {
            Pressed.Add($"{(move.IsDown ? "+" : "-")}{(move.Letter == default ? $"{move.Key:X2}" : move.Letter)}");
            Typed += move is { IsDown: true, Letter: not default(char) } ? move.Letter : "";
        }
    }

    // Mouse and pen
    public void Do(Point place, IReadOnlyList<MouseMove> moves) => Clicked.Add((place, string.Join(' ', moves)));
    public void Turn(Point place, int notches) => Clicked.Add((place, $"{notches}"));

    /// <summary>Whether the app shows what the pen draws, and after how many looks.</summary>
    public int? InkShowsAfter { get; set; } = 0;
    public IReadOnlyList<Point> Drawn { get; private set; } = [];

    public void Follow(IReadOnlyList<Point> way) => Drawn = way;

    public Picture Of(Area area)
    {
        if (Drawn.Count > 0 && InkShowsAfter-- == 0)
        {
            ink = Drawn.Distinct().ToDictionary(place => place, _ => 0xFF0000);
        }
        return new Picture(area, [.. from y in Enumerable.Range(area.Top, area.Height) from x in Enumerable.Range(area.Left, area.Width) select ink.GetValueOrDefault(new Point(x, y))]);
    }

    public Picture Of(nint window, Area outline) => Of(outline);

    // Text in pictures
    public int LongestSide { get; set; } = 5000;
    public List<PrintedWord> Printed { get; } = [];
    public IReadOnlyList<PrintedWord> Read(int[] pixels, int width, int height) => Printed;

    // Apps and addresses
    public List<AppInfo> Installed { get; } = [];
    public int Listed { get; private set; }
    public List<string> Started { get; } = [];
    public string[] BrowserCommands { get; set; } = [];

    IReadOnlyList<AppInfo> IAppFolder.Read()
    {
        Listed++;
        return [.. Installed];
    }

    void IAppFolder.Start(string id) => Started.Add(id);
    void IWebBrowser.Open(Uri address) => Started.Add(address.AbsoluteUri);
    public IEnumerable<string> Commands() => BrowserCommands;

    // The rest
    public DesktopPlace? Desktops { get; set; }
    DesktopPlace? IDesktopList.Read() => Desktops;

    public string Wallpaper { get; set; } = "";
    public string[] WallpaperFiles { get; set; } = [];
    public string Current() => Wallpaper;
    public IEnumerable<string> Files() => WallpaperFiles;
    public bool Use(string file)
    {
        Wallpaper = file;
        return true;
    }

    public float Level { get; set; } = 0.5f;
    public bool IsMuted { get; private set; }
    public void Mute(bool isMuted) => IsMuted = isMuted;

    // Music and videos
    public IReadOnlyList<IMediaPlayer> Players { get; set; } = [];
    IReadOnlyList<IMediaPlayer> IMediaPlayers.All() => Players;

    public MicrophoneUse[]? MicrophoneUses { get; set; }
    IReadOnlyList<MicrophoneUse>? IMicrophoneLog.Read() => MicrophoneUses;

    public SoundMemory? Recording { get; private set; }
    public void Start(SoundMemory memory) => Recording = memory;

    public TimeSpan Now { get; private set; } = TimeSpan.FromHours(1);
    public void Wait(TimeSpan time) => Now += time;
}

internal enum Stubbornness
{
    None,
    UntilKeyPress,
    UntilFolded,
    Forever,
}

internal sealed class PretendWindow(nint id)
{
    public nint Id { get; } = id;
    public string Title { get; set; } = "";
    public string App { get; set; } = "";
    public string ClassName { get; set; } = "";
    public nint Owner { get; set; }
    public bool IsVisible { get; set; } = true;
    public bool IsHidden { get; set; }
    public bool IsTool { get; set; }
    public bool IsFolded { get; set; }
    public bool IsFull { get; set; }
    public Area Outline { get; set; } = new(100, 100, 500, 400);

    /// <summary>How much larger it is than it looks.</summary>
    public int Border { get; set; }
    public List<PretendThing> Things { get; } = [];

    public PretendThing Has(ThingType type, string name = "", string value = "")
    {
        var thing = new PretendThing($"{Id}.{Things.Count}", type) { Name = name, Value = value };
        Things.Add(thing);
        return thing;
    }
}

/// <summary>Change Name to rename it after it was read, and IsGone to let it disappear.</summary>
internal sealed class PretendThing(string id, ThingType type) : IThing
{
    public string Id { get; } = id;
    public ThingType Type { get; } = type;
    public string Name { get; set; } = "";
    public string Value { get; set; } = "";
    public string ClassName { get; set; } = "";
    public bool IsEnabled { get; set; } = true;
    public bool IsPassword { get; set; }
    public bool HasFocus { get; set; }
    public bool IsSelected { get; set; }
    public bool IsOn { get; set; }
    public Area? Place { get; set; } = new(200, 200, 240, 220);
    public bool IsEmpty { get; set; } = true;
    public string Shown { get; set; } = "";
    public bool IsGone { get; set; }
    public bool TakesPress { get; set; }
    public int Presses { get; private set; }

    public string NameNow => IsGone ? throw new GoneException() : Name;
    public string ClassNameNow => ClassName;
    public bool IsEnabledNow => IsEnabled;
    public bool IsPasswordNow => IsGone ? throw new GoneException() : IsPassword;
    public Area PlaceNow => Place ?? default;

    public bool Press()
    {
        Presses += TakesPress ? 1 : 0;
        return TakesPress;
    }

    /// <summary>What else happens at that moment.</summary>
    public Action WhenFocused { get; set; } = () => { };

    public void Focus()
    {
        HasFocus = true;
        WhenFocused();
    }
}

/// <summary>Plays music as far as anyone can tell.</summary>
internal sealed class PretendPlayer : IMediaPlayer
{
    public bool IsPlaying { get; init; }
    public bool IsDeaf { get; init; }
    public List<MediaChange> Told { get; } = [];

    public bool Change(MediaChange how)
    {
        Told.Add(how);
        return !IsDeaf;
    }
}
