using System.Reflection;
using Xunit;

namespace Jarvis.Desktop.Tests;

public class BoundaryTests
{
    private static readonly Assembly Core = typeof(Core.Desktop).Assembly;

    /// <summary>What the rules may use: none of it can start a program, touch files, wait, or call the system.</summary>
    private static readonly string[] Allowed =
        ["System.Runtime", "System.Collections", "System.IO.Compression", "System.Linq", "System.Memory", "System.Runtime.InteropServices", "System.Threading"];

    [Fact]
    public void The_rules_reach_the_computer_only_through_their_ports()
    {
        Assert.Empty(Core.GetReferencedAssemblies().Select(used => used.Name).Except(Allowed));
        Assert.DoesNotContain(
            Core.GetTypes().SelectMany(type => type.GetMethods(BindingFlags.Static | BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic | BindingFlags.DeclaredOnly)),
            method => method.Attributes.HasFlag(MethodAttributes.PinvokeImpl));
    }
}
