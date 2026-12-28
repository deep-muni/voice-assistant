using System.Reflection;
using Microsoft.Web.WebView2.Core;

namespace Jarvis.Desktop;

/// <summary>The files of the ui folder, which are part of this program. The page gets nothing else, not even from the internet.</summary>
internal static class Pages
{
    private const string Start = "window.html";
    private const string Rules =
        "Content-Security-Policy: default-src 'none'; script-src 'self'; style-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'\r\n" +
        "X-Content-Type-Options: nosniff\r\nCache-Control: no-store\r\n";

    private static readonly Dictionary<string, string> Types = new()
    {
        [".html"] = "text/html; charset=utf-8",
        [".css"] = "text/css; charset=utf-8",
        [".js"] = "text/javascript; charset=utf-8",
    };

    public static CoreWebView2WebResourceResponse Answer(CoreWebView2Environment environment, Uri asked, Uri address)
    {
        var name = asked.AbsolutePath == "/" ? Start : asked.AbsolutePath[1..];
        var file = asked.Host == address.Host ? Assembly.GetExecutingAssembly().GetManifestResourceStream(name) : null;
        return file is null || !Types.TryGetValue(Path.GetExtension(name), out var type)
            ? environment.CreateWebResourceResponse(null, 404, "Not Found", Rules)
            : environment.CreateWebResourceResponse(file, 200, "OK", $"Content-Type: {type}\r\n{Rules}");
    }
}
