using System.Runtime.InteropServices;
using System.Text.Json;
using Microsoft.Web.WebView2.Core;
using Jarvis.Desktop.Core;
using Jarvis.Desktop.Native;

namespace Jarvis.Desktop;

/// <summary>
/// Shows the screen from the ui folder. Each line that comes in is a state for the page, and each line that goes out is
/// what the user did there. The window closes when there are no more lines.
/// </summary>
internal sealed class JarvisWindow
{
    private static readonly Uri Address = new("https://jarvis.example/");
    private static readonly string Folder = Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "VoiceAssistant");
    private static readonly string PlaceFile = Path.Combine(Folder, "place.json");
    private readonly Frame frame = new();
    private readonly TextWriter output;

    private JarvisWindow(TextWriter output) => this.output = output;

    public static void Run(TextReader input, TextWriter output)
    {
        // Windows only lets the thread that made a window look after it, and WebView2 wants that thread to be STA.
        var thread = new Thread(() => new JarvisWindow(output).Show(input));
        thread.SetApartmentState(ApartmentState.STA);
        thread.Start();
        thread.Join();
    }

    private void Show(TextReader input)
    {
        SynchronizationContext.SetSynchronizationContext(frame.Thread);
        frame.Closing += () => Tell(new Press { Did = "close" });
        _ = Fill(input);
        frame.RunUntilClosed();
    }

    private async Task Fill(TextReader input)
    {
        try
        {
            var page = await Open();
            page.WebMessageReceived += (_, message) => Hear(message);
            frame.Placed += spot => page.PostWebMessageAsJson(JsonSerializer.Serialize(new Opening(spot.OpensRight, spot.OpensUp, spot.Room), Messages.Default.Opening));
            page.ProcessFailed += (_, _) => frame.Close();
            page.Navigate(Address.AbsoluteUri);
            _ = Task.Run(() => Pass(input, page));
        }
        catch (Exception error)
        {
            Tell(new Press { Did = "failed", Text = error.Message });
            frame.Close();
        }
    }

    private async Task<CoreWebView2> Open()
    {
        CoreWebView2Environment.SetLoaderDllFolderPath(Path.Combine(AppContext.BaseDirectory, "runtimes", $"win-{RuntimeInformation.ProcessArchitecture.ToString().ToLowerInvariant()}", "native"));
        var environment = await CoreWebView2Environment.CreateAsync(userDataFolder: Folder);
        var options = environment.CreateCoreWebView2ControllerOptions();
        options.IsInPrivateModeEnabled = true;
        var controller = await environment.CreateCoreWebView2ControllerAsync(frame.Handle, options);
        controller.DefaultBackgroundColor = System.Drawing.Color.Transparent;
        frame.Chosen = LastPlace();
        frame.Holds(controller);

        var page = controller.CoreWebView2;
        Restrict(page.Settings);
        page.NavigationStarting += (_, navigation) => navigation.Cancel = navigation.Uri != Address.AbsoluteUri;
        page.NewWindowRequested += (_, popup) => popup.Handled = true;
        page.PermissionRequested += (_, permission) => permission.State = CoreWebView2PermissionState.Deny;
        page.AddWebResourceRequestedFilter("*", CoreWebView2WebResourceContext.All);
        page.WebResourceRequested += (_, asked) => asked.Response = Pages.Answer(environment, new Uri(asked.Request.Uri), Address);
        return page;
    }

    private static void Restrict(CoreWebView2Settings settings)
    {
        settings.AreDevToolsEnabled = false;
        settings.AreDefaultContextMenusEnabled = false;
        settings.AreHostObjectsAllowed = false;
        settings.AreBrowserAcceleratorKeysEnabled = false;
        settings.IsStatusBarEnabled = false;
        settings.IsZoomControlEnabled = false;
        settings.IsGeneralAutofillEnabled = false;
        settings.IsPasswordAutosaveEnabled = false;
    }

    private void Pass(TextReader input, CoreWebView2 page)
    {
        while (input.ReadLine() is { } state)
        {
            frame.Thread.Post(_ => page.PostWebMessageAsJson(state), null);
        }
        frame.Thread.Post(_ => frame.Close(), null);
    }

    private void Hear(CoreWebView2WebMessageReceivedEventArgs message)
    {
        if (message.Source != Address.AbsoluteUri || JsonSerializer.Deserialize(message.WebMessageAsJson, Messages.Default.Press) is not { } press)
        {
            return;
        }
        switch (press.Did)
        {
            case "show":
                frame.Reveal(new Area(press.Left, press.Top, press.Left + press.Width, press.Top + press.Height));
                break;
            case "grab":
                frame.Grab();
                break;
            case "drag":
                frame.Drag();
                break;
            case "drop":
                KeepPlace();
                break;
            case "nudge":
                frame.Nudge(press.Right, press.Down);
                KeepPlace();
                break;
            case "ready":
                frame.Place();
                Tell(press);
                break;
            default:
                Tell(press);
                break;
        }
    }

    private static Point? LastPlace()
    {
        try
        {
            return JsonSerializer.Deserialize(File.ReadAllText(PlaceFile), Messages.Default.Point);
        }
        catch (Exception error) when (error is IOException or UnauthorizedAccessException or JsonException)
        {
            return null;
        }
    }

    private void KeepPlace()
    {
        if (frame.Chosen is not { } place)
        {
            return;
        }
        try
        {
            File.WriteAllText(PlaceFile, JsonSerializer.Serialize(place, Messages.Default.Point));
        }
        catch (Exception error) when (error is IOException or UnauthorizedAccessException)
        {
            // The orb stays where it is now; only the next start will not know about it.
        }
    }

    private void Tell(Press press) => output.WriteLine(JsonSerializer.Serialize(press, Messages.Default.Press));
}
