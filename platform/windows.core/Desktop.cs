namespace Jarvis.Desktop.Core;

/// <summary>All that Jarvis can do on the desktop, put together from what the computer offers.</summary>
public sealed class Desktop
{
    private readonly Ports ports;

    public Desktop(Ports ports)
    {
        this.ports = ports;
        var keyboard = new Keyboard(ports.Keys);
        Apps = new InstalledApps(ports.Apps);
        Windows = new OpenWindows(ports.Windows, new WindowKinds(ports.Browsers), keyboard, ports.Clock);
        Screen = new Screen(ports.Reader, Windows, new Pointer(ports.Mouse, ports.Pen, ports.Camera, Windows, ports.Clock), keyboard);
        Surroundings = new Surroundings(ports.Browser, ports.Desktops, keyboard, ports.Clock, ports.Wallpapers, ports.Volume, ports.Microphone);
        Speakers = new Speakers(ports.Speakers, ports.Clock);
        Media = new Media(ports.Players);
    }

    public InstalledApps Apps { get; }
    public OpenWindows Windows { get; }
    public Screen Screen { get; }
    public Surroundings Surroundings { get; }
    public Speakers Speakers { get; }
    public Media Media { get; }

    /// <summary>A picture of one window, with every text in it, so that secrets can be hidden before anyone sees it.</summary>
    public PictureInfo Picture(nint window) => ports.Camera.Of(window, Windows.Size(window)).Shrunk(Screen.Texts(window), ports.Letters);
}
