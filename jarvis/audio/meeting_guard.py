"""Notices meetings: any Windows app that uses the microphone, except screen recorders."""
import re
import time

from jarvis.windows import ScriptWatch

STALE_SECONDS = 15
MEETING_SCRIPT = r"""$root = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\microphone'
while ($true) {
  $busy = Get-ChildItem $root -Recurse | Where-Object { $_.GetValue('LastUsedTimeStop') -eq 0 -and $_.PSChildName -notmatch 'IGNORED_APPS' }
  [Console]::Out.WriteLine($(if ($busy) { 'busy' } else { 'free' })); [Console]::Out.Flush()
  Start-Sleep -Seconds 2
}"""


class MeetingGuard:
    """Unknown counts as busy."""

    def __init__(self, recording_apps):
        ignored = "|".join(re.escape(app) for app in ["msrdc.exe", *recording_apps])
        self._is_busy = True
        self._updated_at = 0.0
        self._watch = ScriptWatch("the meeting watch", MEETING_SCRIPT.replace("IGNORED_APPS", ignored), self._update)

    def _update(self, line):
        self._is_busy = line != "free"
        self._updated_at = time.monotonic()

    def is_busy(self):
        return self._is_busy or time.monotonic() - self._updated_at > STALE_SECONDS

    def close(self):
        self._watch.close()
