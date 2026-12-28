using System.Runtime.InteropServices;
using Jarvis.Desktop.Core;
using Xunit;

namespace Jarvis.Desktop.Tests;

public class SpeakersTests
{
    private const int Millisecond = SoundMemory.Rate / 1000;
    private readonly PretendComputer computer = new();

    private short[] Played(int milliseconds) => MemoryMarshal.Cast<byte, short>(computer.Desktop.Speakers.Played($"{milliseconds}")).ToArray();

    private void Plays(short sample, int milliseconds, bool knowsWhen = true)
    {
        var samples = new short[milliseconds * Millisecond];
        Array.Fill(samples, sample);
        computer.Recording!.Add(samples, knowsWhen ? computer.Now : null);
        computer.Wait(TimeSpan.FromMilliseconds(milliseconds));
    }

    [Fact]
    public void Remembering_starts_with_the_first_question()
    {
        Assert.Null(computer.Recording);
        Assert.Empty(Played(100));
        Assert.NotNull(computer.Recording);
    }

    [Theory]
    [InlineData("")]
    [InlineData("0")]
    [InlineData("-5")]
    [InlineData("soon")]
    public void A_question_without_a_length_is_refused(string length)
    {
        Assert.Throws<DesktopException>(() => computer.Desktop.Speakers.Played(length));
        Assert.Null(computer.Recording);
    }

    [Fact]
    public void The_silence_between_two_sounds_is_remembered_too()
    {
        Played(1);
        Plays(5, 100);
        computer.Wait(TimeSpan.FromMilliseconds(100));
        Plays(7, 100, knowsWhen: true);
        var played = Played(300);
        Assert.Equal([5, 0, 7], [played[50 * Millisecond], played[150 * Millisecond], played[250 * Millisecond]]);
        Assert.Equal(300 * Millisecond, played.Length);
    }

    [Fact]
    public void Sound_without_a_time_follows_the_last()
    {
        Played(1);
        Plays(5, 100, knowsWhen: false);
        Assert.All(Played(100), sample => Assert.Equal(5, sample));
    }

    [Fact]
    public void Only_the_last_half_minute_is_kept()
    {
        Played(1);
        Plays(5, 1000);
        Plays(7, 30000);
        var played = Played(60000);
        Assert.Equal(30000 * Millisecond, played.Length);
        Assert.All(played, sample => Assert.Equal(7, sample));
        computer.Wait(TimeSpan.FromMinutes(1));
        Assert.Empty(Played(60000));
    }

    [Fact]
    public void Lost_speakers_are_reported_until_they_are_back()
    {
        Played(1);
        computer.Recording!.Fails("no device");
        Assert.Contains("no device", Assert.Throws<DesktopException>(() => Played(100)).Message);
        computer.Recording.Fails("");
        Assert.Empty(Played(100));
    }
}
