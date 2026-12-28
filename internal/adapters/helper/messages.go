package helper

import (
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"image"
	"io"
	"math"
	"strings"

	"github.com/deep-muni/voice-assistant/internal/core/desktop"
)

const (
	coloursPerPixel = 3
	largestSide     = 4096
)

// request and reply are one line of JSON each. platform/protocol.json holds an example of all of them, which the tests of
// both sides keep to.
type request struct {
	ID     int    `json:"id"`
	Action string `json:"action"`
	App    string `json:"app,omitempty"`
	Window int64  `json:"window,omitempty"`
	Value  string `json:"value,omitempty"`
	// Element is the number of something in the window, and Expected the name it had.
	Element  int    `json:"element,omitempty"`
	Expected string `json:"expected,omitempty"`
	Points   []int  `json:"points,omitempty"`
	// Terminal means that it is meant for a terminal.
	Terminal bool `json:"terminal,omitempty"`
}

type reply struct {
	ID              int       `json:"id"`
	Error           string    `json:"error"`
	Apps            []app     `json:"apps"`
	Windows         []window  `json:"windows"`
	Elements        []element `json:"elements"`
	Volume          int       `json:"volume"`
	Appeared        bool      `json:"appeared"`
	Picture         picture   `json:"picture"`
	MicrophoneUsers []string  `json:"microphoneUsers"`
	Played          []byte    `json:"played"`
}

type app struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type window struct {
	ID        int64              `json:"id"`
	Title     string             `json:"title"`
	App       string             `json:"app"`
	Kind      desktop.WindowKind `json:"kind"`
	Front     bool               `json:"front"`
	Minimised bool               `json:"minimised"`
}

type element struct {
	Number int    `json:"number"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Value  string `json:"value"`
	State  string `json:"state"`
}

// picture has red, green and blue for each pixel, zipped, and every text in it.
type picture struct {
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Pixels string `json:"pixels"`
	Texts  []text `json:"texts"`
}

type text struct {
	Text     string `json:"text"`
	IsSecret bool   `json:"isSecret"`
	Left     int    `json:"left"`
	Top      int    `json:"top"`
	Right    int    `json:"right"`
	Bottom   int    `json:"bottom"`
}

// each puts everything in a list into the words of the core.
func each[From, To any](list []From, inOwnWords func(From) To) []To {
	all := make([]To, len(list))
	for i, one := range list {
		all[i] = inOwnWords(one)
	}
	return all
}

func (p picture) unpacked() (desktop.Picture, error) {
	if p.Width < 1 || p.Height < 1 || p.Width > largestSide || p.Height > largestSide {
		return desktop.Picture{}, fmt.Errorf("a picture of %d by %d", p.Width, p.Height)
	}
	packed, err := zlib.NewReader(base64.NewDecoder(base64.StdEncoding, strings.NewReader(p.Pixels)))
	if err != nil {
		return desktop.Picture{}, fmt.Errorf("unpack the picture: %w", err)
	}
	colours := make([]byte, p.Width*p.Height*coloursPerPixel)
	if _, err := io.ReadFull(packed, colours); err != nil {
		return desktop.Picture{}, fmt.Errorf("unpack the picture: %w", err)
	}
	seen := image.NewRGBA(image.Rect(0, 0, p.Width, p.Height))
	for i := range p.Width * p.Height {
		copy(seen.Pix[i*4:], colours[i*coloursPerPixel:(i+1)*coloursPerPixel])
		seen.Pix[i*4+3] = 0xFF
	}
	return desktop.Picture{Image: seen, Texts: each(p.Texts, func(one text) desktop.PictureText {
		return desktop.PictureText{Text: one.Text, IsSecret: one.IsSecret, Place: image.Rect(one.Left, one.Top, one.Right, one.Bottom)}
	})}, nil
}

// samplesOf reads sound of 16 bits a sample.
func samplesOf(sound []byte) []float32 {
	samples := make([]float32, len(sound)/2)
	for i := range samples {
		samples[i] = float32(int16(binary.LittleEndian.Uint16(sound[2*i:]))) / -math.MinInt16
	}
	return samples
}
