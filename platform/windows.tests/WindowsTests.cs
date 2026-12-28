using Jarvis.Desktop.Core;
using Xunit;

namespace Jarvis.Desktop.Tests;

public class WindowsTests
{
    private readonly PretendComputer computer = new();

    [Fact]
    public void Without_windows_the_list_is_empty() => Assert.Empty(computer.Desktop.Windows.List());

    [Fact]
    public void Only_windows_from_the_taskbar_are_listed_and_the_front_one_is_marked()
    {
        computer.Opens(1, "Letter").IsFolded = true;
        computer.Opens(2, "Shopping");
        computer.Opens(3, "Floating tools").IsTool = true;
        computer.Opens(4, "Suspended").IsHidden = true;
        computer.Opens(5, "Never shown").IsVisible = false;
        computer.Opens(6, "");
        computer.Opens(7, "Inside of a Store app").ClassName = "Windows.UI.Core.CoreWindow";
        computer.Opens(8, "Save?").Owner = 2;
        Assert.Equal([new WindowInfo(2, "Shopping", "notepad", null, true, false), new WindowInfo(1, "Letter", "notepad", null, false, true)], computer.Desktop.Windows.List());
    }

    [Theory]
    [InlineData("anything", "ConsoleWindowClass", "terminal")]
    [InlineData("WindowsTerminal", "", "terminal")]
    [InlineData("MSEdge", "Chrome_WidgetWin_1", "browser")]
    [InlineData("mspaint", "", "drawing")]
    [InlineData("quoted", "", "browser")]
    [InlineData("PLAIN", "", "browser")]
    [InlineData("notepad", "", null)]
    [InlineData("", "", null)]
    public void A_window_for_which_other_rules_count_is_recognised(string app, string windowClass, string? kind)
    {
        computer.BrowserCommands = ["\"C:\\Program Files\\Example\\quoted.exe\" --start", "C:\\Example\\plain.EXE", ""];
        computer.Opens(1, "Window", app).ClassName = windowClass;
        Assert.Equal(kind, computer.Desktop.Windows.List().Single().Kind);
    }

    [Theory]
    [InlineData(0)]
    [InlineData(1)]
    [InlineData(2)]
    public void A_window_comes_to_the_front_even_when_the_system_first_refuses(int stubbornness)
    {
        computer.Opens(1, "Letter").IsFull = true;
        computer.Opens(2, "Shopping");
        computer.Refuses = (Stubbornness)stubbornness;
        computer.Desktop.Windows.BringToFront(1);
        Assert.Equal(1, computer.Front);
        Assert.True(computer.Windows[0].IsFull);
    }

    [Fact]
    public void A_window_that_stays_behind_is_reported()
    {
        computer.Opens(1, "Letter");
        computer.Opens(2, "Shopping");
        computer.Refuses = Stubbornness.Forever;
        Assert.Throws<DesktopException>(() => computer.Desktop.Windows.BringToFront(1));
    }

    [Fact]
    public void The_dialog_of_a_window_comes_to_the_front_instead_of_it()
    {
        computer.Opens(1, "Letter").IsFolded = true;
        computer.Opens(2, "Save?").Owner = 1;
        computer.Opens(3, "Shopping");
        computer.Desktop.Windows.BringToFront(1);
        Assert.Equal(2, computer.Front);
    }

    [Theory]
    [InlineData("left", -8, 508)]
    [InlineData("right", 492, 1008)]
    public void A_window_fills_half_of_the_screen_without_a_gap(string side, int left, int right)
    {
        var window = computer.Opens(1, "Letter");
        window.Border = 8;
        computer.Desktop.Windows.Arrange(1, side);
        Assert.Equal(new Area(left, 0, right, 768), window.Outline);
    }

    [Fact]
    public void Windows_are_made_full_folded_and_closed()
    {
        var window = computer.Opens(1, "Letter");
        computer.Desktop.Windows.Arrange(1, "maximise");
        Assert.True(window.IsFull);
        computer.Desktop.Windows.Arrange(1, "minimise");
        Assert.True(window.IsFolded);
        Assert.Throws<DesktopException>(() => computer.Desktop.Windows.Arrange(1, "upside down"));
        computer.Desktop.Windows.Close(1);
        Assert.Empty(computer.Windows);
        Assert.Throws<DesktopException>(() => computer.Desktop.Windows.Close(1));
    }
}
