using System.Diagnostics;
using System.Runtime.InteropServices;
using System.Runtime.InteropServices.Marshalling;
using Jarvis.Desktop.Core;

namespace Jarvis.Desktop.Native;

/// <summary>Listens to what Windows sends to the speakers.</summary>
internal sealed class SpeakerRecorder : ISpeakerRecorder
{
    private const int Shared = 0;
    private const uint WhatIsPlayed = 0x20000, Convert = 0x80000000, ConvertWell = 0x08000000;
    private const uint Silent = 2, WrongTime = 4;
    private static readonly TimeSpan Pause = TimeSpan.FromMilliseconds(50), DeviceCheck = TimeSpan.FromSeconds(2);

    public void Start(SoundMemory memory) => new Thread(() => Listen(memory)) { IsBackground = true, Name = "speakers" }.Start();

    private static void Listen(SoundMemory memory)
    {
        while (true)
        {
            try
            {
                FollowDevice(memory);
            }
            catch (Exception error)
            {
                // Speakers come and go, such as with headphones or a dock.
                memory.Fails(error.Message);
                Thread.Sleep(DeviceCheck);
            }
        }
    }

    /// <summary>Returns when other speakers are in use.</summary>
    private static void FollowDevice(SoundMemory memory)
    {
        var device = SoundDevices.SpeakersInUse();
        device.GetId(out var name);
        var client = SoundDevices.Open<IAudioClient>(device);
        var format = new SoundFormat { Kind = 1, Channels = 1, Rate = SoundMemory.Rate, BytesPerSecond = SoundMemory.Rate * sizeof(short), BytesPerFrame = sizeof(short), Bits = 16 };
        client.Initialize(Shared, WhatIsPlayed | Convert | ConvertWell, TimeSpan.TicksPerSecond, 0, in format, 0);
        client.GetService(typeof(IAudioCaptureClient).GUID, out var service);
        var packets = (IAudioCaptureClient)service;
        client.Start();
        memory.Fails("");
        try
        {
            for (var check = Stopwatch.StartNew(); ;)
            {
                Take(packets, memory);
                Thread.Sleep(Pause);
                if (check.Elapsed < DeviceCheck)
                {
                    continue;
                }
                check.Restart();
                SoundDevices.SpeakersInUse().GetId(out var inUse);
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

    private static unsafe void Take(IAudioCaptureClient packets, SoundMemory memory)
    {
        for (packets.GetNextPacketSize(out var waiting); waiting > 0; packets.GetNextPacketSize(out waiting))
        {
            packets.GetBuffer(out var data, out var count, out var flags, out _, out var time);
            var samples = (flags & Silent) != 0 ? new short[count] : new ReadOnlySpan<short>((void*)data, (int)count);
            // Windows counts this time the same way as the clock.
            memory.Add(samples, (flags & WrongTime) != 0 ? null : TimeSpan.FromTicks((long)time));
            packets.ReleaseBuffer(count);
        }
    }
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
