using Jarvis.Desktop.Core;
using Xunit;

namespace Jarvis.Desktop.Tests;

public class MediaTests
{
    private readonly PretendComputer computer = new();

    private string After(string how, params PretendPlayer[] players)
    {
        computer.Players = players;
        computer.Desktop.Media.Change(how);
        return string.Join(' ', players.Select(player => player.Told.Count == 0 ? "-" : string.Join('+', player.Told)));
    }

    [Fact]
    public void Everything_that_plays_is_paused_and_nothing_else() =>
        Assert.Equal("- Pause Pause", After("pause", new(), new() { IsPlaying = true }, new() { IsPlaying = true }));

    [Fact]
    public void The_one_used_last_goes_on() => Assert.Equal("Play -", After("play", new(), new()));

    [Fact]
    public void What_plays_already_is_left_alone() => Assert.Equal("- -", After("play", new(), new() { IsPlaying = true }));

    [Theory]
    [InlineData("next", "- Next")]
    [InlineData("previous", "- Previous")]
    public void Skipping_is_for_the_one_that_plays(string how, string told) => Assert.Equal(told, After(how, new(), new() { IsPlaying = true }));

    [Fact]
    public void Skipping_also_works_while_it_is_paused() => Assert.Equal("Next -", After("next", new(), new()));

    [Fact]
    public void It_says_so_when_there_is_nothing_to_change()
    {
        foreach (var how in new[] { "pause", "play", "next", "previous", "louder", "" })
        {
            Assert.Throws<DesktopException>(() => After(how));
        }
        Assert.Throws<DesktopException>(() => After("pause", new PretendPlayer()));
    }

    [Fact]
    public void A_player_that_does_not_listen_is_no_success()
    {
        var deaf = new PretendPlayer { IsPlaying = true, IsDeaf = true };
        var other = new PretendPlayer { IsPlaying = true };
        Assert.Throws<DesktopException>(() => After("pause", deaf, other));
        Assert.Equal([MediaChange.Pause], other.Told);
    }
}
