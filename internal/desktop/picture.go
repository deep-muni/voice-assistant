package desktop

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"regexp"
	"strings"

	"github.com/deep-muni/voice-assistant/internal/tools"
)

const (
	coloursPerPixel = 3
	largestSide     = 4096
)

// Picture is how a window looks, with every text in it, so that secrets can be hidden before anyone sees it.
type Picture struct {
	Width  int           `json:"width"`
	Height int           `json:"height"`
	Pixels string        `json:"pixels"`
	Texts  []PictureText `json:"texts"`
}

// PictureText is a text and where it can be seen. A secret one is hidden whatever it says.
type PictureText struct {
	Text     string `json:"text"`
	IsSecret bool   `json:"isSecret"`
	Left     int    `json:"left"`
	Top      int    `json:"top"`
	Right    int    `json:"right"`
	Bottom   int    `json:"bottom"`
}

// showsSecrets are titles of files and pages that are made of secrets, which may not be readable as text.
var showsSecrets = regexp.MustCompile(`(?i)(?:^|[\s/\\•●])\.env\b|secret|credential|password|passwd|private key|access key|api key|\.(?:pem|pfx|p12|key|kdbx)\b|id_(?:rsa|ed25519)|vault|jarvis\.local`)

var errSecretPicture = errors.New("there may be passwords or keys in that window, so no picture is taken of it")

// Picture is taken of one window only, never of what covers it.
func (h *Helper) Picture(ctx context.Context, window Window) (Picture, error) {
	answer, err := h.ask(ctx, request{Action: "picture", Window: window.ID})
	return answer.Picture, err
}

// see returns the window as a PNG without its secrets. Nothing of it is kept.
func (h *Hands) see(ctx context.Context) ([]byte, error) {
	if isOneOf(h.window, terminals) || showsSecrets.MatchString(h.window.Title) {
		return nil, errSecretPicture
	}
	picture, err := h.screen.Picture(ctx, h.window)
	if err != nil {
		return nil, err
	}
	return picture.withoutSecrets()
}

func (p Picture) withoutSecrets() ([]byte, error) {
	seen, err := p.unpacked()
	if err != nil {
		return nil, fmt.Errorf("unpack the picture: %w", err)
	}
	before := ""
	for _, text := range p.Texts {
		// A label such as "Password:" and what belongs to it are often two texts.
		if text.IsSecret || tools.HoldsSecret(text.Text) || !tools.HoldsSecret(before) && tools.HoldsSecret(before+" "+text.Text) {
			draw.Draw(seen, image.Rect(text.Left, text.Top, text.Right, text.Bottom), image.NewUniform(color.Black), image.Point{}, draw.Src)
		}
		before = strings.TrimSpace(text.Text)
	}
	var out bytes.Buffer
	if err := png.Encode(&out, seen); err != nil {
		return nil, fmt.Errorf("write the picture: %w", err)
	}
	return out.Bytes(), nil
}

func (p Picture) unpacked() (*image.RGBA, error) {
	if p.Width < 1 || p.Height < 1 || p.Width > largestSide || p.Height > largestSide {
		return nil, fmt.Errorf("its size is %d by %d", p.Width, p.Height)
	}
	packed, err := zlib.NewReader(base64.NewDecoder(base64.StdEncoding, strings.NewReader(p.Pixels)))
	if err != nil {
		return nil, err
	}
	colours := make([]byte, p.Width*p.Height*coloursPerPixel)
	if _, err := io.ReadFull(packed, colours); err != nil {
		return nil, err
	}
	seen := image.NewRGBA(image.Rect(0, 0, p.Width, p.Height))
	for i := range p.Width * p.Height {
		copy(seen.Pix[i*4:], colours[i*coloursPerPixel:(i+1)*coloursPerPixel])
		seen.Pix[i*4+3] = 0xFF
	}
	return seen, nil
}
