using System.Runtime.InteropServices;
using Jarvis.Desktop.Core;

namespace Jarvis.Desktop.Native;

/// <summary>A point as Windows lays it out in memory.</summary>
[StructLayout(LayoutKind.Sequential)]
internal struct NativePoint
{
    public int X, Y;

    public static implicit operator Point(NativePoint point) => new(point.X, point.Y);
    public static implicit operator NativePoint(Point point) => new() { X = point.X, Y = point.Y };
}

/// <summary>An area as Windows lays it out in memory.</summary>
[StructLayout(LayoutKind.Sequential)]
internal struct NativeArea
{
    public int Left, Top, Right, Bottom;

    public static implicit operator Area(NativeArea area) => new(area.Left, area.Top, area.Right, area.Bottom);
}
