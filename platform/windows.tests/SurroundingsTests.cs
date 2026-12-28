using Jarvis.Desktop.Core;
using Xunit;

namespace Jarvis.Desktop.Tests;

public class SurroundingsTests
{
    private const string ToTheRight = "+5B +11 +27 -27 -11 -5B", ToTheLeft = "+5B +11 +25 -25 -11 -5B";
    private readonly PretendComputer computer = new();
    private readonly Surroundings surroundings;

    public SurroundingsTests() => surroundings = computer.Desktop.Surroundings;

    [Fact]
    public void Only_secure_web_addresses_are_opened()
    {
        surroundings.Browse("https://example.com/a?b=c");
        foreach (var address in new[] { "", "example.com", "http://example.com/", "file:///C:/Windows/System32/calc.exe", @"C:\Windows", "ms-settings:" })
        {
            Assert.Throws<DesktopException>(() => surroundings.Browse(address));
        }
        Assert.Equal(["https://example.com/a?b=c"], computer.Started);
    }

    [Theory]
    [InlineData("next", ToTheRight)]
    [InlineData("previous", ToTheLeft)]
    [InlineData("2", "")]
    [InlineData("4", ToTheRight + " " + ToTheRight)]
    [InlineData("1", ToTheLeft)]
    public void A_desktop_is_reached_step_by_step(string which, string pressed)
    {
        computer.Desktops = new DesktopPlace(1, 4);
        surroundings.GoToDesktop(which);
        Assert.Equal(pressed, string.Join(' ', computer.Pressed));
    }

    [Fact]
    public void A_desktop_that_does_not_exist_is_not_looked_for()
    {
        Assert.Throws<DesktopException>(() => surroundings.GoToDesktop("1"));
        foreach (var (place, which) in new (DesktopPlace, string)[] { (new(0, 1), "2"), (new(0, 3), "0"), (new(0, 3), "4"), (new(-1, 3), "2"), (new(0, 3), "home") })
        {
            computer.Desktops = place;
            Assert.Throws<DesktopException>(() => surroundings.GoToDesktop(which));
        }
        Assert.Empty(computer.Pressed);
    }

    [Theory]
    [InlineData("", 50, false)]
    [InlineData("up", 60, false)]
    [InlineData("down", 40, false)]
    [InlineData("mute", 50, true)]
    [InlineData("100", 100, false)]
    [InlineData("0", 0, false)]
    public void The_volume_changes_and_is_told(string change, int volume, bool isMuted)
    {
        Assert.Equal(volume, surroundings.ChangeVolume(change));
        Assert.Equal(isMuted, computer.IsMuted);
    }

    [Fact]
    public void The_volume_stays_within_its_limits()
    {
        computer.Level = 0.95f;
        Assert.Equal(100, surroundings.ChangeVolume("up"));
        computer.Level = 0.05f;
        Assert.Equal(0, surroundings.ChangeVolume("down"));
        Assert.Throws<DesktopException>(() => surroundings.ChangeVolume("101"));
        Assert.Throws<DesktopException>(() => surroundings.ChangeVolume("louder"));
    }

    [Fact]
    public void Naming_a_volume_also_ends_the_silence()
    {
        surroundings.ChangeVolume("mute");
        surroundings.ChangeVolume("30");
        Assert.False(computer.IsMuted);
    }

    [Fact]
    public void The_wallpaper_becomes_another_picture()
    {
        computer.Wallpaper = @"C:\old.jpg";
        computer.WallpaperFiles = [@"c:\OLD.JPG", @"C:\notes.txt", @"C:\new.PNG"];
        surroundings.ChangeWallpaper();
        Assert.Equal(@"C:\new.PNG", computer.Wallpaper);
        computer.WallpaperFiles = [@"C:\new.png"];
        Assert.Throws<DesktopException>(surroundings.ChangeWallpaper);
    }

    [Fact]
    public void Only_apps_that_still_record_use_the_microphone()
    {
        Assert.Throws<DesktopException>(() => surroundings.MicrophoneUsers());
        computer.MicrophoneUses = [new("C:#Program Files#Meetings#meet.exe", 0), new("Recorder", 133000), new("Chat", 0)];
        Assert.Equal(["meet.exe", "Chat"], surroundings.MicrophoneUsers());
    }

    [Fact]
    public void Apps_are_listed_once_and_only_those_can_be_opened()
    {
        computer.Installed.Add(new("notepad-id", "Notepad"));
        var apps = computer.Desktop.Apps;
        apps.Open("notepad-id");
        Assert.Throws<DesktopException>(() => apps.Open(@"C:\virus.exe"));
        Assert.Equal((1, "notepad-id"), (computer.Listed, Assert.Single(computer.Started)));
        computer.Installed.Add(new("paint-id", "Paint"));
        Assert.Single(apps.List());
        Assert.Equal(2, apps.List(fresh: true).Count);
    }
}
