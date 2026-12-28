using System.Collections.Concurrent;
using System.Runtime.InteropServices;

namespace Jarvis.Desktop;

/// <summary>Brings work from other threads to the one that owns the window, which also carries on after each await.</summary>
internal sealed partial class WindowThread(nint window) : SynchronizationContext
{
    public const uint WorkWaiting = 0x8000;
    private readonly ConcurrentQueue<Action> waiting = new();

    public override void Post(SendOrPostCallback work, object? state)
    {
        waiting.Enqueue(() => work(state));
        PostMessageW(window, WorkWaiting, 0, 0);
    }

    public override void Send(SendOrPostCallback work, object? state) => throw new NotSupportedException("Waiting for the window can block it forever. Use Post.");

    public void DoWork()
    {
        while (waiting.TryDequeue(out var work))
        {
            work();
        }
    }

    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static partial bool PostMessageW(nint window, uint message, nint first, nint second);
}
