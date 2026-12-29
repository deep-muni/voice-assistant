using Jarvis.Desktop.Core;

namespace Jarvis.Desktop.Native;

/// <summary>Connects everything the rules need to Windows.</summary>
internal static class Machine
{
    public static Ports Open()
    {
        var browsers = new Browsers();
        return new Ports(
            new WindowSystem(), new ScreenReader(), new Keys(), new Mouse(), new Pen(), new Camera(), new LetterReader(), new AppFolder(), browsers,
            browsers, new DesktopList(), new Wallpapers(), new Volume(), new MicrophoneLog(), new SpeakerRecorder(), new Clock(), new MediaPlayers());
    }
}
