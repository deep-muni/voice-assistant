using System.Runtime.InteropServices;
using System.Runtime.InteropServices.Marshalling;
using Jarvis.Desktop.Core;

namespace Jarvis.Desktop.Native;

/// <summary>The volume of the speakers in use.</summary>
internal sealed class Volume : IVolume
{
    private static readonly Guid Nobody = Guid.Empty;

    public float Level
    {
        get
        {
            Control().GetMasterVolumeLevelScalar(out var level);
            return level;
        }
        set => Control().SetMasterVolumeLevelScalar(value, in Nobody);
    }

    public void Mute(bool isMuted) => Control().SetMute(isMuted ? 1 : 0, in Nobody);

    /// <summary>Asked for each time, because the user can change to other speakers.</summary>
    private static IAudioEndpointVolume Control() => SoundDevices.Open<IAudioEndpointVolume>(SoundDevices.SpeakersInUse());
}

/// <summary>Finds the speakers in use.</summary>
internal static partial class SoundDevices
{
    private const int Speakers = 0, Multimedia = 1;
    private const uint AnyContext = 23;
    private static readonly Guid DeviceList = new("bcde0395-e52f-467c-8e3d-c4579291692e");

    public static IMMDevice SpeakersInUse()
    {
        var listType = typeof(IMMDeviceEnumerator).GUID;
        Marshal.ThrowExceptionForHR(CoCreateInstance(in DeviceList, 0, AnyContext, in listType, out var devices));
        devices.GetDefaultAudioEndpoint(Speakers, Multimedia, out var device);
        return device;
    }

    public static T Open<T>(IMMDevice device)
    {
        device.Activate(typeof(T).GUID, AnyContext, 0, out var opened);
        return (T)opened;
    }

    [LibraryImport("ole32.dll")]
    private static partial int CoCreateInstance(in Guid type, nint outer, uint context, in Guid wanted, out IMMDeviceEnumerator created);
}

[GeneratedComInterface, Guid("a95664d2-9614-4f35-a746-de8db63617e6")]
internal partial interface IMMDeviceEnumerator
{
    void EnumAudioEndpoints(int flow, uint states, out nint devices);
    void GetDefaultAudioEndpoint(int flow, int role, out IMMDevice device);
}

[GeneratedComInterface, Guid("d666063f-1587-4e43-81f1-b948e807363f")]
internal partial interface IMMDevice
{
    void Activate(in Guid type, uint context, nint parameters, [MarshalUsing(typeof(ComInterfaceMarshaller<object>))] out object created);
    void OpenPropertyStore(uint access, out nint properties);
    void GetId([MarshalAs(UnmanagedType.LPWStr)] out string id);
}

/// <summary>Windows finds each method by its position, so the ones Jarvis does not call have to stay.</summary>
[GeneratedComInterface, Guid("5cdf2c82-841e-4546-9722-0cf74078229a")]
internal partial interface IAudioEndpointVolume
{
    void RegisterControlChangeNotify(nint notify);
    void UnregisterControlChangeNotify(nint notify);
    void GetChannelCount(out uint count);
    void SetMasterVolumeLevel(float decibels, in Guid source);
    void SetMasterVolumeLevelScalar(float level, in Guid source);
    void GetMasterVolumeLevel(out float decibels);
    void GetMasterVolumeLevelScalar(out float level);
    void SetChannelVolumeLevel(uint channel, float decibels, in Guid source);
    void SetChannelVolumeLevelScalar(uint channel, float level, in Guid source);
    void GetChannelVolumeLevel(uint channel, out float decibels);
    void GetChannelVolumeLevelScalar(uint channel, out float level);
    void SetMute(int muted, in Guid source);
    void GetMute(out int muted);
}
