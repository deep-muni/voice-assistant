using Jarvis.Desktop.Core;
using Xunit;

namespace Jarvis.Desktop.Tests;

public class SpotTests
{
    private static readonly Area Screen = new(0, 0, 1920, 1080);

    [Fact]
    public void The_orb_starts_at_the_bottom_in_the_middle_and_opens_upwards()
    {
        var spot = Spot.On(Screen, 1, null);
        Assert.Equal(960, spot.Orb.X);
        Assert.InRange(spot.Orb.Y, 1000, 1080);
        Assert.True(spot.OpensUp);
    }

    [Theory]
    [InlineData(100, 100, true, false)]
    [InlineData(1800, 1000, false, true)]
    public void It_opens_to_the_side_with_more_room(int x, int y, bool right, bool up)
    {
        var spot = Spot.On(Screen, 1, new Point(x, y));
        Assert.Equal((new Point(x, y), right, up), (spot.Orb, spot.OpensRight, spot.OpensUp));
    }

    [Fact]
    public void It_stays_on_the_screen_when_its_place_is_gone()
    {
        var spot = Spot.On(Screen, 1.5, new Point(5000, -300));
        Assert.InRange(spot.Orb.X, 1, 1919);
        Assert.InRange(spot.Orb.Y, 1, 1079);
    }
}
