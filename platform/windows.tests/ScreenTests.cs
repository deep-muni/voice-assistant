using System.IO.Compression;
using Jarvis.Desktop.Core;
using Xunit;

namespace Jarvis.Desktop.Tests;

public class ScreenTests
{
    private const nint Letter = 1;
    private readonly PretendComputer computer = new();
    private readonly PretendWindow window;
    private readonly Screen screen;

    public ScreenTests()
    {
        window = computer.Opens(Letter, "Letter");
        screen = computer.Desktop.Screen;
    }

    private int NumberOf(string name) => screen.Read(Letter).Single(element => element.Name == name).Number;

    [Fact]
    public void An_empty_window_has_nothing_to_read() => Assert.Empty(screen.Read(Letter));

    [Fact]
    public void Everything_useful_is_read_with_its_state()
    {
        window.Has(ThingType.Field, "Name", "Ada").HasFocus = true;
        window.Has(ThingType.Checkbox, "Remember me").IsOn = true;
        window.Has(ThingType.Button, "Send").IsEnabled = false;
        window.Has(ThingType.Text, "Send");
        window.Has(ThingType.Image);
        window.Has(ThingType.Other, "Frame");
        Assert.Equal([new(1, "field", "Name", "Ada", "focused"), new(2, "checkbox", "Remember me", "", "on"), new(3, "button", "Send", "", "disabled")], screen.Read(Letter));
    }

    [Fact]
    public void What_a_password_field_holds_is_never_read()
    {
        window.Has(ThingType.Field, "Password", "secret").IsPassword = true;
        Assert.Equal([new(1, "field", "Password", "", "password")], screen.Read(Letter));
        Assert.Equal([new TextPlace("", true, 200, 200, 240, 220)], screen.Texts(Letter));
    }

    [Theory]
    [InlineData(true, 1)]
    [InlineData(false, 0)]
    public void A_large_part_only_counts_as_an_area_when_it_is_empty(bool isEmpty, int read)
    {
        var canvas = window.Has(ThingType.Container, "Canvas");
        (canvas.Place, canvas.IsEmpty) = (new Area(100, 100, 400, 300), isEmpty);
        window.Has(ThingType.Container, "Small");
        var found = screen.Read(Letter);
        Assert.Equal(read, found.Count);
        Assert.All(found, area => Assert.Equal(("area", "300 × 200 pixels"), (area.Kind, area.Value)));
    }

    [Fact]
    public void A_terminal_shows_its_newest_lines()
    {
        var terminal = window.Has(ThingType.Text, "zsh");
        (terminal.ClassName, terminal.Shown) = ("TermControl", new string('x', 5000) + "\r\n$ ls   \r\n\r\n");
        var read = screen.Read(Letter).Single();
        Assert.Equal(("terminal", 4000), (read.Kind, read.Value.Length));
        Assert.EndsWith("x\n$ ls", read.Value);
    }

    [Fact]
    public void Dialogs_are_read_before_their_window_and_long_lists_end()
    {
        for (var i = 0; i < 300; i++)
        {
            window.Has(ThingType.Item, $"Row {i}");
        }
        var dialog = computer.Opens(2, "Save?");
        dialog.Owner = Letter;
        dialog.Has(ThingType.Button, "Yes");
        var read = screen.Read(Letter);
        Assert.Equal("Yes", read[0].Name);
        Assert.Equal(220, read.Count);
    }

    [Fact]
    public void A_thing_keeps_its_number_until_the_window_changes_it()
    {
        window.Has(ThingType.Button, "Send");
        var number = NumberOf("Send");
        window.Things.Insert(0, new PretendThing("new", ThingType.Button) { Name = "Attach" });
        Assert.Equal(number, NumberOf("Send"));
    }

    [Fact]
    public void A_button_is_pressed_without_the_mouse_where_the_app_allows_it()
    {
        var button = window.Has(ThingType.Button, "Send");
        button.TakesPress = true;
        screen.Click(Letter, NumberOf("Send"), "Send", "", []);
        Assert.Equal(1, button.Presses);
        Assert.Empty(computer.Clicked);
    }

    [Theory]
    [InlineData("", "LeftDown LeftUp")]
    [InlineData("right", "RightDown RightUp")]
    [InlineData("double", "LeftDown LeftUp LeftDown LeftUp")]
    public void Otherwise_its_middle_is_clicked(string how, string moves)
    {
        window.Has(ThingType.Item, "Photo");
        screen.Click(Letter, NumberOf("Photo"), "Photo", how, []);
        Assert.Equal([(new Point(219, 209), moves)], computer.Clicked);
    }

    [Theory]
    [InlineData(0, 0, 200, 200)]
    [InlineData(10000, 10000, 239, 219)]
    public void A_place_inside_it_can_be_clicked(int across, int down, int x, int y)
    {
        window.Has(ThingType.Image, "Map");
        screen.Click(Letter, NumberOf("Map"), "Map", "", [across, down]);
        Assert.Equal(new Point(x, y), computer.Clicked.Single().Place);
    }

    [Fact]
    public void Nothing_is_clicked_that_is_not_what_was_read()
    {
        var button = window.Has(ThingType.Button, "Cancel");
        var number = NumberOf("Cancel");
        void Click(params int[] place) => screen.Click(Letter, number, "Cancel", "", place);

        Assert.Throws<DesktopException>(() => Click(10001, 0));
        Assert.Throws<DesktopException>(() => Click(5));
        Assert.Throws<GoneException>(() => screen.Click(Letter, 99, "Cancel", "", []));
        Assert.Throws<GoneException>(() => screen.Click(2, number, "Cancel", "", []));
        button.Name = "Delete everything";
        Assert.Throws<DesktopException>(() => Click());
        (button.Name, button.IsEnabled) = ("Cancel", false);
        Assert.Throws<DesktopException>(() => Click());
        (button.IsEnabled, button.Place) = (true, null);
        Assert.Throws<DesktopException>(() => Click());
        button.IsGone = true;
        Assert.Throws<GoneException>(() => Click());
        Assert.Empty(computer.Clicked);
        Assert.Equal(0, button.Presses);
    }

    [Fact]
    public void Nothing_is_clicked_where_another_window_covers_it()
    {
        window.Has(ThingType.Item, "Photo");
        var number = NumberOf("Photo");
        window.Things[0].Place = new Area(900, 700, 910, 710);
        Assert.Contains("covers", Assert.Throws<DesktopException>(() => screen.Click(Letter, number, "Photo", "", [])).Message);
        Assert.Empty(computer.Clicked);
    }

    [Fact]
    public void Text_goes_to_the_field_that_was_named()
    {
        window.Has(ThingType.Field, "Name");
        screen.Type(Letter, NumberOf("Name"), "Name", "Ada\r\nLovelace", isTerminal: false);
        Assert.Equal("AdaLovelace", computer.Typed);
        Assert.Equal(["+a", "-a", "+0D", "-0D", "+L", "-L"], computer.Pressed[4..10]);
    }

    [Fact]
    public void Nothing_is_ever_typed_into_a_password_field()
    {
        var field = window.Has(ThingType.Field, "Password");
        field.IsPassword = true;
        Assert.Throws<DesktopException>(() => screen.Type(Letter, NumberOf("Password"), "Password", "hunter2", isTerminal: false));
        field.HasFocus = true;
        Assert.Throws<DesktopException>(() => screen.Type(Letter, 0, "", "hunter2", isTerminal: false));
        Assert.Throws<DesktopException>(() => screen.Press(Letter, "a", isTerminal: true));
        Assert.Empty(computer.Pressed);
    }

    [Theory]
    [InlineData("TermControl", "zsh")]
    [InlineData("", "Terminal 1, bash")]
    public void A_terminal_only_gets_keys_that_are_meant_for_one(string className, string name)
    {
        var terminal = window.Has(ThingType.Field, name);
        (terminal.ClassName, terminal.HasFocus) = (className, true);
        Assert.Throws<DesktopException>(() => screen.Press(Letter, "enter", isTerminal: false));
        Assert.Empty(computer.Pressed);
        screen.Press(Letter, "enter", isTerminal: true);
        Assert.Equal(["+0D", "-0D"], computer.Pressed);
    }

    [Fact]
    public void Nothing_is_typed_when_another_window_comes_to_the_front_in_between()
    {
        window.Has(ThingType.Field, "Name").WhenFocused = () => computer.Opens(2, "Chat");
        Assert.Throws<DesktopException>(() => screen.Type(Letter, NumberOf("Name"), "Name", "Ada", isTerminal: false));
        Assert.Empty(computer.Pressed);
    }

    [Fact]
    public void No_key_is_pressed_when_nobody_knows_where_it_would_go()
    {
        Assert.Throws<DesktopException>(() => screen.Press(Letter, "enter", isTerminal: true));
        Assert.Empty(computer.Pressed);
    }

    [Theory]
    [InlineData("ctrl+shift+s", "+11 +10 +53 -53 -10 -11")]
    [InlineData("f12", "+7B -7B")]
    public void Keys_are_held_together(string keys, string pressed)
    {
        window.Has(ThingType.Field, "Name").HasFocus = true;
        screen.Press(Letter, keys, isTerminal: false);
        Assert.Equal(pressed, string.Join(' ', computer.Pressed));
    }

    [Theory]
    [InlineData("ctrl+hyper")]
    [InlineData("f13")]
    [InlineData("")]
    public void An_unknown_key_is_refused_before_anything_is_pressed(string keys)
    {
        window.Has(ThingType.Field, "Name").HasFocus = true;
        Assert.Throws<DesktopException>(() => screen.Press(Letter, keys, isTerminal: false));
        Assert.Empty(computer.Pressed);
    }

    [Theory]
    [InlineData("up", "5")]
    [InlineData("down", "-5")]
    public void The_middle_of_the_window_is_scrolled(string direction, string notches)
    {
        screen.Scroll(Letter, 0, direction);
        Assert.Equal([(new Point(300, 250), notches)], computer.Clicked);
        Assert.Throws<DesktopException>(() => screen.Scroll(Letter, 0, "sideways"));
    }

    [Theory]
    [InlineData(0, true)]
    [InlineData(4, true)]
    [InlineData(20, false)]
    [InlineData(null, false)]
    public void A_line_only_counts_as_drawn_when_it_can_be_seen(int? showsAfter, bool appeared)
    {
        var canvas = window.Has(ThingType.Container, "Canvas");
        canvas.Place = new Area(100, 100, 401, 301);
        // The first picture is taken before the pen moves.
        computer.InkShowsAfter = showsAfter;
        Assert.Equal(appeared, screen.Draw(Letter, NumberOf("Canvas"), "Canvas", [0, 0, 10000, 5000]));
        Assert.Equal((new Point(100, 100), new Point(400, 200)), (computer.Drawn[0], computer.Drawn[^1]));
        Assert.All(computer.Drawn.Zip(computer.Drawn.Skip(1)), step => Assert.True(Math.Abs(step.Second.X - step.First.X) <= 9));
    }

    [Theory]
    [InlineData(new[] { 0, 0 })]
    [InlineData(new[] { 0, 0, 5 })]
    [InlineData(new[] { 0, 0, 0, -1 })]
    public void A_line_that_leaves_the_canvas_is_refused(int[] points)
    {
        window.Has(ThingType.Image, "Canvas");
        Assert.Throws<DesktopException>(() => screen.Draw(Letter, NumberOf("Canvas"), "Canvas", points));
        Assert.Empty(computer.Drawn);
    }

    [Fact]
    public void A_picture_comes_with_all_texts_whether_told_or_only_painted()
    {
        window.Has(ThingType.Field, "Token", "abc");
        computer.Printed.AddRange([new("world", 60, 21, 90, 40), new("Hello", 20, 20, 50, 40), new("below", 20, 60, 50, 80)]);
        var picture = computer.Desktop.Picture(Letter);
        Assert.Equal((400, 300), (picture.Width, picture.Height));
        Assert.Equal(["Token\nabc", "Hello world", "below"], picture.Texts.Select(text => text.Text));
        Assert.Equal(new TextPlace("Hello world", false, 7, 7, 403, 24), picture.Texts[1]);
        using var pixels = new MemoryStream();
        new ZLibStream(new MemoryStream(picture.Pixels), CompressionMode.Decompress).CopyTo(pixels);
        Assert.Equal(400 * 300 * 3, pixels.Length);
    }

    [Fact]
    public void A_large_window_is_sent_smaller()
    {
        computer.LongestSide = 10000;
        window.Outline = new Area(0, 0, 2560, 100);
        window.Has(ThingType.Text, "Total").Place = new Area(1000, 50, 1100, 70);
        var picture = computer.Desktop.Picture(Letter);
        Assert.Equal((1280, 50), (picture.Width, picture.Height));
        Assert.Equal([new TextPlace("Total", false, 497, 22, 553, 38)], picture.Texts);
    }

    [Fact]
    public void There_is_no_picture_when_it_can_not_be_checked_for_secrets()
    {
        computer.LongestSide = 700;
        Assert.Throws<DesktopException>(() => computer.Desktop.Picture(Letter));
        computer.LongestSide = 5000;
        for (var i = 0; i < 6001; i++)
        {
            window.Has(ThingType.Text, "word");
        }
        Assert.Throws<DesktopException>(() => computer.Desktop.Picture(Letter));
    }
}
