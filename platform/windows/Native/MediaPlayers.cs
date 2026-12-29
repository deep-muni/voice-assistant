using Jarvis.Desktop.Core;
using Windows.Media.Control;

namespace Jarvis.Desktop.Native;

/// <summary>What Windows shows with the media keys: every app, and every website in a browser, that plays something.</summary>
internal sealed class MediaPlayers : IMediaPlayers
{
    public IReadOnlyList<IMediaPlayer> All()
    {
        var manager = GlobalSystemMediaTransportControlsSessionManager.RequestAsync().AsTask().GetAwaiter().GetResult();
        var current = manager.GetCurrentSession()?.SourceAppUserModelId;
        return [.. manager.GetSessions().OrderByDescending(session => session.SourceAppUserModelId == current).Select(session => new Player(session))];
    }

    private sealed class Player(GlobalSystemMediaTransportControlsSession session) : IMediaPlayer
    {
        public bool IsPlaying => session.GetPlaybackInfo()?.PlaybackStatus == GlobalSystemMediaTransportControlsSessionPlaybackStatus.Playing;

        /// <summary>Windows would also say yes to skipping where there is nothing to skip to.</summary>
        private bool Can(MediaChange how) => session.GetPlaybackInfo()?.Controls is { } offered && how switch
        {
            MediaChange.Next => offered.IsNextEnabled,
            MediaChange.Previous => offered.IsPreviousEnabled,
            _ => true,
        };

        public bool Change(MediaChange how) => Can(how) && (how switch
        {
            MediaChange.Pause => session.TryPauseAsync(),
            MediaChange.Play => session.TryPlayAsync(),
            MediaChange.Next => session.TrySkipNextAsync(),
            _ => session.TrySkipPreviousAsync(),
        }).AsTask().GetAwaiter().GetResult();
    }
}
