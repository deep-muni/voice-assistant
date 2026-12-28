package desktop

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/deep-muni/voice-assistant/internal/core/models"
)

// allWhite is a picture of 40 by 40 with one text for every 10 rows.
func allWhite(t *testing.T, texts ...PictureText) Picture {
	t.Helper()
	const side = 40
	var packed bytes.Buffer
	packing := zlib.NewWriter(&packed)
	if _, err := packing.Write(bytes.Repeat([]byte{0xFF}, side*side*coloursPerPixel)); err != nil {
		t.Fatal(err)
	}
	if err := packing.Close(); err != nil {
		t.Fatal(err)
	}
	for i := range texts {
		texts[i].Top, texts[i].Bottom, texts[i].Right = i*10, i*10+10, side
	}
	return Picture{Width: side, Height: side, Pixels: base64.StdEncoding.EncodeToString(packed.Bytes()), Texts: texts}
}

func isHidden(t *testing.T, picture []byte, row int) bool {
	t.Helper()
	seen, err := png.Decode(bytes.NewReader(picture))
	if err != nil {
		t.Fatal(err)
	}
	return color.GrayModel.Convert(seen.At(20, row*10+5)).(color.Gray).Y == 0
}

func TestSecretsAreBlackInAPicture(t *testing.T) {
	picture, err := allWhite(t, PictureText{Text: "Milk and eggs"}, PictureText{Text: "DB_PASSWORD=hunter2hunter2"}, PictureText{Text: "anything", IsSecret: true}, PictureText{Text: "4111 1111 1111 1111"}).withoutSecrets()
	if err != nil {
		t.Fatal(err)
	}
	for row, want := range []bool{false, true, true, true} {
		if isHidden(t, picture, row) != want {
			t.Errorf("text %d hidden: %v, want %v", row, !want, want)
		}
	}
}

func TestASecretBesideItsLabelIsHiddenToo(t *testing.T) {
	picture, err := allWhite(t, PictureText{Text: "Password:"}, PictureText{Text: "hunter2hunter2"}, PictureText{Text: "Sign in"}).withoutSecrets()
	if err != nil {
		t.Fatal(err)
	}
	if !isHidden(t, picture, 1) || isHidden(t, picture, 2) {
		t.Error("hid the wrong text")
	}
}

func TestADrawingIsShownToTheModel(t *testing.T) {
	paint := in("mspaint", "Untitled - Paint", Element{Number: 6, Kind: "area", Name: "Canvas"})
	paint.picture = allWhite(t)
	hands := NewHands(paint, nil, private)
	try(t, hands, "read_window", `{}`)
	for tool, arguments := range map[string]string{"draw": `{"number":6,"strokes":[[[10,10],[20,20]]]}`, "see_window": `{}`} {
		result, err := hands.Use(t.Context(), models.Call{Tool: tool, Arguments: json.RawMessage(arguments)}, "")
		if err != nil || len(result.Picture) == 0 {
			t.Errorf("%s gave %+v, %v", tool, result, err)
		}
	}
}

func TestNoPictureIsTakenWhereSecretsAreLikely(t *testing.T) {
	for _, window := range []*desk{in("Code", ".env - shop - Visual Studio Code"), in("notepad", "id_rsa - Notepad"), in("chrome", "Key vault - Azure"), in("WindowsTerminal", "zsh")} {
		window.picture = allWhite(t)
		hands := NewHands(window, nil, private)
		try(t, hands, "read_window", `{}`)
		result, err := hands.Use(t.Context(), models.Call{Tool: "see_window", Arguments: json.RawMessage(`{}`)}, "")
		if err != nil || result.Picture != nil {
			t.Errorf("%s was shown, %v", window.windows[0].Title, err)
		}
	}
}

func TestADamagedPictureIsNotShown(t *testing.T) {
	for _, damaged := range []Picture{{}, {Width: 1 << 20, Height: 1 << 20}, {Width: 4, Height: 4, Pixels: "nonsense"}, {Width: 400, Height: 400, Pixels: allWhite(t).Pixels}} {
		if picture, err := damaged.withoutSecrets(); err == nil || picture != nil {
			t.Errorf("%dx%d was shown", damaged.Width, damaged.Height)
		}
	}
	if !strings.Contains(errSecretPicture.Error(), "no picture") {
		t.Error("the model is not told why it sees nothing")
	}
}
