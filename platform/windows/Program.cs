using System.Text;
using Jarvis.Desktop;
using Jarvis.Desktop.Core;
using Jarvis.Desktop.Native;

Display.UseRealPixels();
Console.InputEncoding = new UTF8Encoding(false);
using var output = new StreamWriter(Console.OpenStandardOutput(), new UTF8Encoding(false)) { AutoFlush = true };

switch (args)
{
    case []:
        Helper.Run(Console.In, output, new Desktop(Machine.Open()));
        break;
    case ["window"]:
        JarvisWindow.Run(Console.In, output);
        break;
    default:
        Console.Error.WriteLine("Usage: dotnet jarvis-desktop.dll [window]");
        return 1;
}
return 0;
