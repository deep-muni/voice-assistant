using System.Runtime.InteropServices;

namespace Jarvis.Desktop.Core;

/// <summary>
/// Remembers for half a minute what the speakers played, so Jarvis can tell a video from its user. It is kept in memory only.
/// Its samples are 16-bit, 16000 a second, and counted from the start of the clock.
/// </summary>
public sealed class SoundMemory(IClock clock)
{
    public const int Rate = 16000;
    private const int Kept = Rate * 30, Gap = Rate / 50;

    private readonly object access = new();
    private readonly short[] recent = new short[Kept];
    /// <summary>The number of the next sample.</summary>
    private long end = Sample(clock.Now);
    private string failure = "";

    /// <summary>Nothing comes while nothing plays, so there can be a gap before the sound. Without a time it follows the last one.</summary>
    public void Add(ReadOnlySpan<short> samples, TimeSpan? playedAt)
    {
        lock (access)
        {
            if (playedAt is { } time && Sample(time) > end + Gap)
            {
                FillUpTo(Sample(time));
            }
            foreach (var sample in samples)
            {
                recent[end++ % Kept] = sample;
            }
        }
    }

    /// <summary>Says why nothing is heard at the moment, or that it is again when there is no reason.</summary>
    public void Fails(string reason)
    {
        lock (access)
        {
            failure = reason;
        }
    }

    /// <summary>The sound up to this moment, or nothing when all was silent.</summary>
    public byte[] Last(TimeSpan time)
    {
        lock (access)
        {
            if (failure.Length > 0)
            {
                throw new DesktopException($"I can't tell what the speakers play: {failure}");
            }
            FillUpTo(Sample(clock.Now));
            var samples = new short[Math.Min(Math.Min(Kept, end), Sample(time))];
            for (var i = 0; i < samples.Length; i++)
            {
                samples[i] = recent[(end - samples.Length + i) % Kept];
            }
            return samples.AsSpan().ContainsAnyExcept((short)0) ? MemoryMarshal.AsBytes(samples.AsSpan()).ToArray() : [];
        }
    }

    private void FillUpTo(long place)
    {
        for (end = Math.Max(end, place - Kept); end < place; end++)
        {
            recent[end % Kept] = 0;
        }
    }

    private static long Sample(TimeSpan time) => (long)((Int128)time.Ticks * Rate / TimeSpan.TicksPerSecond);
}

/// <summary>Starts to remember with the first question, so that nothing is recorded for those who never ask.</summary>
public sealed class Speakers(ISpeakerRecorder recorder, IClock clock)
{
    private SoundMemory? memory;

    public byte[] Played(string milliseconds)
    {
        if (!int.TryParse(milliseconds, out var asked) || asked <= 0)
        {
            throw new DesktopException("That is not a length of time.");
        }
        if (memory is null)
        {
            memory = new SoundMemory(clock);
            recorder.Start(memory);
        }
        return memory.Last(TimeSpan.FromMilliseconds(asked));
    }
}
