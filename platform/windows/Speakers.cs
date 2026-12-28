using System.Diagnostics;
using System.Runtime.InteropServices;
using System.Runtime.InteropServices.Marshalling;

namespace Jarvis.Desktop;

/// <summary>
/// Remembers for half a minute what the speakers played, so Jarvis can tell a video from its user. It is kept in memory only.
/// </summary>
internal static class Speakers
{
    private const int Rate = 16000, Kept = Rate * 30, Gap = Rate / 50;
    private const long TicksPerSecond = 10_000_000;
    private const int Shared = 0;
    private const uint WhatIsPlayed = 0x20000, Convert = 0x80000000, ConvertWell = 0x08000000;
    private const uint Silent = 2, WrongTime = 4;
    private static readonly TimeSpan Pause = TimeSpan.FromMilliseconds(50), DeviceCheck = TimeSpan.FromSeconds(2);

    private static readonly object Access = new();
    private static readonly short[] Recent = new short[Kept];
    /// <summary>The number of the next sample, counted from the start of the computer.</summary>
    private static long _end;
    private static Thread? _listener;
    private static string _failure = "";

    private static void Remember()
    {
        lock (Access)
        {
            if (_listener is null)
            {
                _end = Now();
                _listener = new Thread(Listen) { IsBackground = true, Name = "speakers" };
                _listener.Start();
            }
        }
    }

    /// <summary>16-bit samples, 16000 a second, up to this moment. Nothing when all was silent. The first request starts to remember.</summary>
    public static byte[] Played(string milliseconds)
    {
        if (!int.TryParse(milliseconds, out var asked) || asked <= 0)
        {
            throw new DesktopException("That is not a length of time.");
        }
        Remember();
        lock (Access)
        {
            if (_failure.Length > 0)
            {
                throw new DesktopException($"I can't tell what the speakers play: {_failure}");
            }
            FillUpTo(Now());
            var count = (int)Math.Min(Kept, (long)asked * Rate / 1000);
            var samples = new short[count];
            for (var i = 0; i < count; i++)
            {
                samples[i] = Recent[(_end - count + i) % Kept];
            }
            return samples.AsSpan().ContainsAnyExcept((short)0) ? MemoryMarshal.AsBytes(samples.AsSpan()).ToArray() : [];
        }
    }

    private static void Listen()
    {
        while (true)
        {
            try
            {
                FollowDevice();
            }
            catch (Exception error)
            {
                // Speakers come and go, such as with headphones or a dock.
                lock (Access)
                {
                    _failure = error.Message;
                }
                Thread.Sleep(DeviceCheck);
            }
        }
    }

    /// <summary>Returns when other speakers are in use.</summary>
    private static void FollowDevice()
    {
        var device = Sound.SpeakersInUse();
        device.GetId(out var name);
        var client = Sound.Open<IAudioClient>(device);
        var format = new SoundFormat { Kind = 1, Channels = 1, Rate = Rate, BytesPerSecond = Rate * sizeof(short), BytesPerFrame = sizeof(short), Bits = 16 };
        client.Initialize(Shared, WhatIsPlayed | Convert | ConvertWell, TicksPerSecond, 0, in format, 0);
        client.GetService(typeof(IAudioCaptureClient).GUID, out var service);
        var packets = (IAudioCaptureClient)service;
        client.Start();
        lock (Access)
        {
            _failure = "";
        }
        try
        {
            for (var check = Stopwatch.StartNew(); ;)
            {
                Take(packets);
                Thread.Sleep(Pause);
                if (check.Elapsed < DeviceCheck)
                {
                    continue;
                }
                check.Restart();
                Sound.SpeakersInUse().GetId(out var inUse);
                if (inUse != name)
                {
                    return;
                }
            }
        }
        finally
        {
            client.Stop();
        }
    }

    private static unsafe void Take(IAudioCaptureClient packets)
    {
        for (packets.GetNextPacketSize(out var waiting); waiting > 0; packets.GetNextPacketSize(out waiting))
        {
            packets.GetBuffer(out var data, out var count, out var flags, out _, out var time);
            lock (Access)
            {
                // Nothing comes while nothing plays.
                var start = (flags & WrongTime) != 0 ? _end : (long)time * Rate / TicksPerSecond;
                if (start > _end + Gap)
                {
                    FillUpTo(start);
                }
                var samples = (flags & Silent) != 0 ? new short[count] : new ReadOnlySpan<short>((void*)data, (int)count);
                foreach (var sample in samples)
                {
                    Recent[_end++ % Kept] = sample;
                }
            }
            packets.ReleaseBuffer(count);
        }
    }

    private static void FillUpTo(long place)
    {
        for (_end = Math.Max(_end, place - Kept); _end < place; _end++)
        {
            Recent[_end % Kept] = 0;
        }
    }

    private static long Now() => (long)((Int128)Stopwatch.GetTimestamp() * Rate / Stopwatch.Frequency);
}

[StructLayout(LayoutKind.Sequential, Pack = 2)]
internal struct SoundFormat
{
    public ushort Kind, Channels;
    public uint Rate, BytesPerSecond;
    public ushort BytesPerFrame, Bits, Extra;
}

/// <summary>Windows finds each method by its position, so the ones Jarvis does not call have to stay.</summary>
[GeneratedComInterface, Guid("1cb9ad4c-dbfa-4c32-b178-c2f568a703b2")]
internal partial interface IAudioClient
{
    void Initialize(int share, uint flags, long length, long period, in SoundFormat format, nint session);
    void GetBufferSize(out uint frames);
    void GetStreamLatency(out long latency);
    void GetCurrentPadding(out uint frames);
    void IsFormatSupported(int share, in SoundFormat format, out nint closest);
    void GetMixFormat(out nint format);
    void GetDevicePeriod(out long usual, out long least);
    void Start();
    void Stop();
    void Reset();
    void SetEventHandle(nint handle);
    void GetService(in Guid type, [MarshalUsing(typeof(ComInterfaceMarshaller<object>))] out object service);
}

[GeneratedComInterface, Guid("c8adbd64-e71e-48a0-a4de-185c395cd317")]
internal partial interface IAudioCaptureClient
{
    void GetBuffer(out nint data, out uint frames, out uint flags, out ulong position, out ulong time);
    void ReleaseBuffer(uint frames);
    void GetNextPacketSize(out uint frames);
}
