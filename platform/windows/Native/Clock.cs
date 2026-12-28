using System.Diagnostics;
using Jarvis.Desktop.Core;

namespace Jarvis.Desktop.Native;

/// <summary>The time since Windows started, which Windows also gives for each piece of sound.</summary>
internal sealed class Clock : IClock
{
    public TimeSpan Now => TimeSpan.FromTicks((long)((Int128)Stopwatch.GetTimestamp() * TimeSpan.TicksPerSecond / Stopwatch.Frequency));

    public void Wait(TimeSpan time) => Thread.Sleep(time);
}
