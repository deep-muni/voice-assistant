using System.IO.Compression;

namespace Jarvis.Desktop.Core;

/// <summary>What a part of the screen looks like for a moment, one number for each pixel. It is never kept.</summary>
public sealed class Picture(Area area, int[] pixels)
{
    private const int OnlyColour = 0xFFFFFF, Colours = 3, LongestSide = 1280, Margin = 3;

    /// <summary>Small enough to send, with the texts that may have to be hidden first: those the app tells about and those that are only painted.</summary>
    public PictureInfo Shrunk(IEnumerable<TextPlace> told, ILetterReader reader)
    {
        var printed = PrintedText.In(pixels, area.Width, area.Height, reader)
            .Select(text => text with { Left = text.Left + area.Left, Top = text.Top + area.Top, Right = text.Right + area.Left, Bottom = text.Bottom + area.Top });
        var scale = Math.Min(1, (double)LongestSide / Math.Max(area.Width, area.Height));
        int width = Math.Max(1, (int)(area.Width * scale)), height = Math.Max(1, (int)(area.Height * scale));
        // Rounded outwards, so nothing sticks out from under what is hidden.
        return new PictureInfo(width, height, Packed(width, height), [.. told.Concat(printed).Select(text => text with
        {
            Left = (int)((text.Left - area.Left) * scale) - Margin, Top = (int)((text.Top - area.Top) * scale) - Margin,
            Right = (int)((text.Right - area.Left) * scale) + Margin, Bottom = (int)((text.Bottom - area.Top) * scale) + Margin,
        })]);
    }

    private byte[] Packed(int width, int height)
    {
        var small = new byte[width * height * Colours];
        for (var y = 0; y < height; y++)
        {
            for (var x = 0; x < width; x++)
            {
                var part = new Area(x * area.Width / width, y * area.Height / height, (x + 1) * area.Width / width, (y + 1) * area.Height / height);
                Average(part, small.AsSpan(((y * width) + x) * Colours));
            }
        }
        using var packed = new MemoryStream();
        using (var packing = new ZLibStream(packed, CompressionLevel.Fastest))
        {
            packing.Write(small);
        }
        return packed.ToArray();
    }

    /// <summary>Averaging keeps thin lines visible.</summary>
    private void Average(Area part, Span<byte> colour)
    {
        int red = 0, green = 0, blue = 0, count = Math.Max(1, part.Width) * Math.Max(1, part.Height);
        for (var y = part.Top; y < Math.Max(part.Bottom, part.Top + 1); y++)
        {
            for (var x = part.Left; x < Math.Max(part.Right, part.Left + 1); x++)
            {
                var pixel = pixels[(y * area.Width) + x];
                red += (pixel >> 16) & 0xFF;
                green += (pixel >> 8) & 0xFF;
                blue += pixel & 0xFF;
            }
        }
        (colour[0], colour[1], colour[2]) = ((byte)(red / count), (byte)(green / count), (byte)(blue / count));
    }

    /// <summary>Whether anything right around this point of the screen looks different in the other picture of the same area.</summary>
    public bool DiffersAt(Point point, Picture other)
    {
        for (var y = Math.Max(area.Top, point.Y - 1); y <= Math.Min(area.Bottom - 1, point.Y + 1); y++)
        {
            for (var x = Math.Max(area.Left, point.X - 1); x <= Math.Min(area.Right - 1, point.X + 1); x++)
            {
                var at = ((y - area.Top) * area.Width) + x - area.Left;
                if (((pixels[at] ^ other.At(at)) & OnlyColour) != 0)
                {
                    return true;
                }
            }
        }
        return false;
    }

    private int At(int place) => pixels[place];
}
