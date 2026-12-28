using System.Runtime.InteropServices;
using System.Runtime.InteropServices.Marshalling;

namespace Jarvis.Desktop;

/// <summary>The volume of the speakers in use.</summary>
internal static partial class Sound
{
    private const float Step = 0.1f;
    private const int Speakers = 0, Multimedia = 1;
    private const uint AnyContext = 23;
    private static readonly Guid DeviceList = new("bcde0395-e52f-467c-8e3d-c4579291692e");

    /// <summary>Returns the volume afterwards, as a percentage.</summary>
    public static int Change(string change)
    {
        var speakers = Open<IAudioEndpointVolume>(SpeakersInUse());
        var source = Guid.Empty;
        speakers.GetMasterVolumeLevelScalar(out var level);
        switch (change)
        {
            case "up": speakers.SetMasterVolumeLevelScalar(Math.Min(1f, level + Step), in source); break;
            case "down": speakers.SetMasterVolumeLevelScalar(Math.Max(0f, level - Step), in source); break;
            case "mute": speakers.SetMute(1, in source); break;
            case "unmute": speakers.SetMute(0, in source); break;
            case "": break;
            case var exact when byte.TryParse(exact, out var percent) && percent <= 100:
                speakers.SetMasterVolumeLevelScalar(percent / 100f, in source);
                speakers.SetMute(0, in source);
                break;
            default: throw new DesktopException($"I can't turn the volume '{change}'.");
        }
        speakers.GetMasterVolumeLevelScalar(out level);
        return (int)Math.Round(level * 100);
    }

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
