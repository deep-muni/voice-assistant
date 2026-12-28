package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"regexp"
	"strings"

	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

// Picture is how a window looks, with every text in it, so that secrets can be hidden before anyone sees it.
type Picture struct {
	Image draw.Image
	Texts []PictureText
}

// PictureText is a text and where it can be seen. A secret one is hidden whatever it says.
type PictureText struct {
	Text     string
	IsSecret bool
	Place    image.Rectangle
}

// showsSecrets are titles of files and pages that are made of secrets, which may not be readable as text.
var showsSecrets = regexp.MustCompile(`(?i)(?:^|[\s/\\•●])\.env\b|secret|credential|password|passwd|private key|access key|api key|\.(?:pem|pfx|p12|key|kdbx)\b|id_(?:rsa|ed25519)|vault|jarvis\.local`)

var errSecretPicture = errors.New("there may be passwords or keys in that window, so no picture is taken of it")

// see returns the window as a PNG without its secrets. Nothing of it is kept.
func (h *Hands) see(ctx context.Context) ([]byte, error) {
	if h.window.Kind == Terminal || showsSecrets.MatchString(h.window.Title) {
		return nil, errSecretPicture
	}
	picture, err := h.screen.Picture(ctx, h.window)
	if err != nil {
		return nil, err
	}
	return picture.withoutSecrets()
}

func (p Picture) withoutSecrets() ([]byte, error) {
	if p.Image == nil {
		return nil, errors.New("there is no picture")
	}
	before := ""
	for _, text := range p.Texts {
		// A label such as "Password:" and what belongs to it are often two texts.
		if text.IsSecret || tools.HoldsSecret(text.Text) || !tools.HoldsSecret(before) && tools.HoldsSecret(before+" "+text.Text) {
			draw.Draw(p.Image, text.Place, image.NewUniform(color.Black), image.Point{}, draw.Src)
		}
		before = strings.TrimSpace(text.Text)
	}
	var out bytes.Buffer
	if err := png.Encode(&out, p.Image); err != nil {
		return nil, fmt.Errorf("write the picture: %w", err)
	}
	return out.Bytes(), nil
}
