namespace Jarvis.Desktop.Core;

/// <summary>Music and videos, in whatever app or website they play.</summary>
public sealed class Media(IMediaPlayers players)
{
    /// <summary>Takes "pause", "play", "next" or "previous".</summary>
    public void Change(string how)
    {
        var all = players.All();
        var playing = all.Where(player => player.IsPlaying).ToArray();
        switch (how)
        {
            case "pause":
                Tell(playing, MediaChange.Pause, "Nothing is playing.");
                break;
            case "play":
                if (playing.Length == 0)
                {
                    Tell([.. all.Take(1)], MediaChange.Play, "There is no music or video to go on with.");
                }
                break;
            case "next" or "previous":
                Tell([.. playing.Concat(all).Take(1)], how == "next" ? MediaChange.Next : MediaChange.Previous, "Nothing is playing.");
                break;
            default:
                throw new DesktopException($"I can't '{how}' music or videos.");
        }
    }

    private static void Tell(IMediaPlayer[] wanted, MediaChange change, string otherwise)
    {
        if (wanted.Length == 0)
        {
            throw new DesktopException(otherwise);
        }
        // Each one is told, also after one that does not listen.
        if (wanted.Count(player => player.Change(change)) < wanted.Length)
        {
            throw new DesktopException("The app that plays can't do that right now.");
        }
    }
}
