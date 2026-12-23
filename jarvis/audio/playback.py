"""Knows when Windows is playing sound, such as a video, because the microphone hears that too."""
import time
from collections import deque

from jarvis.windows import ScriptWatch

SAMPLE_SECONDS = 0.1
KEPT_SAMPLES = 600
METER_SCRIPT = r"""Add-Type -TypeDefinition @'
using System; using System.Runtime.InteropServices;
namespace JarvisSound {
[ComImport, Guid("BCDE0395-E52F-467C-8E3D-C4579291692E")] class DeviceEnumerator {}
[Guid("A95664D2-9614-4F35-A746-DE8DB63617E6"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)] interface IDeviceEnumerator { int NotUsed(); [PreserveSig] int GetDefaultAudioEndpoint(int flow, int role, out IDevice device); }
[Guid("D666063F-1587-4E43-81F1-B948E807363F"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)] interface IDevice { [PreserveSig] int Activate(ref Guid id, int context, IntPtr parameters, [MarshalAs(UnmanagedType.IUnknown)] out object result); }
[Guid("C02216F6-8C67-4B5B-9D00-D008E73E0064"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)] interface IMeter { [PreserveSig] int GetPeakValue(out float peak); }
public static class Output { public static float Peak() {
  IDevice device; object result; float peak; var id = typeof(IMeter).GUID;
  var devices = (IDeviceEnumerator)(new DeviceEnumerator());
  if (devices.GetDefaultAudioEndpoint(0, 0, out device) != 0) return 0;
  if (device.Activate(ref id, 23, IntPtr.Zero, out result) != 0) return 0;
  ((IMeter)result).GetPeakValue(out peak); return peak; } } }
'@
while ($true) {
  [Console]::Out.WriteLine($(if ([JarvisSound.Output]::Peak() -gt 0.002) { 'playing' } else { 'silent' })); [Console]::Out.Flush()
  Start-Sleep -Milliseconds 100
}"""


class PlaybackWatch:
    def __init__(self):
        self._playing_at: deque[float] = deque(maxlen=KEPT_SAMPLES)
        self._watch = ScriptWatch("the playback watch", METER_SCRIPT, self._update)

    def _update(self, line):
        if line == "playing":
            self._playing_at.append(time.monotonic())

    def seconds_played_since(self, moment):
        return sum(played_at >= moment for played_at in list(self._playing_at)) * SAMPLE_SECONDS

    def close(self):
        self._watch.close()
