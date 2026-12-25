package sharecard

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"
)

var testPhotoColor = color.RGBA{R: 0x10, G: 0x90, B: 0x20, A: 0xFF}

func testPhoto(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(testPhotoColor), image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// photoPixels counts pixels of the test photo's colour in an encoded card.
func photoPixels(t *testing.T, card []byte) int {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(card))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for y := 0; y < CanvasHeight; y++ {
		for x := 0; x < CanvasWidth; x++ {
			if color.RGBAModel.Convert(img.At(x, y)) == testPhotoColor {
				n++
			}
		}
	}
	return n
}

func TestContainRect(t *testing.T) {
	box := image.Rect(10, 20, 110, 120)
	for _, tc := range []struct {
		src  image.Point
		want image.Rectangle
	}{
		{image.Pt(50, 50), box},
		{image.Pt(400, 200), image.Rect(10, 45, 110, 95)},
		{image.Pt(200, 400), image.Rect(35, 20, 85, 120)},
	} {
		if got := containRect(box, tc.src); got != tc.want {
			t.Errorf("containRect(%v) = %v, want %v", tc.src, got, tc.want)
		}
	}
}

func TestCardsDrawTheProductPhoto(t *testing.T) {
	photo := testPhoto(t, 300, 200)
	cards := map[string]func(photo []byte) ([]byte, error){
		"share": func(p []byte) ([]byte, error) {
			return Render(Data{HasVotes: true, TotalVotes: 3, TopTorroName: "Festuc", TopTorroRank: 1, RatedTorronCount: 4, TopTorroPhoto: p})
		},
		"reveal": func(p []byte) ([]byte, error) {
			return RenderReveal(RevealData{HasEnoughVotes: true, TotalVotes: 60, TopTorroName: "Festuc", TopTorroPhoto: p})
		},
		"wrapped champion": func(p []byte) ([]byte, error) {
			return RenderWrapped(WrappedData{HasEnoughVotes: true, TotalVotes: 60, HasChampion: true, ChampionName: "Festuc", ChampionPhoto: p})
		},
		"wrapped pick": func(p []byte) ([]byte, error) {
			return RenderWrapped(WrappedData{HasEnoughVotes: true, TotalVotes: 60, HasUnpopularPick: true, UnpopularPickName: "Festuc", UnpopularPickPhoto: p})
		},
		"press kit": func(p []byte) ([]byte, error) {
			return RenderPressKit(PressKitData{HasChampion: true, ChampionName: "Festuc", ChampionVotes: 9, ChampionPhoto: p})
		},
	}
	// The whole 3:2 photo fits the box's inner width.
	w := cardPhotoW - 2*cardPhotoPad
	want := w * (w * 200 / 300)
	for name, render := range cards {
		t.Run(name, func(t *testing.T) {
			with, err := render(photo)
			if err != nil {
				t.Fatal(err)
			}
			if got := photoPixels(t, with); got != want {
				t.Errorf("photo covers %d px, want %d", got, want)
			}
			// No photo, or the SVG drawing: still renders, without one.
			for _, p := range [][]byte{nil, []byte("<svg/>")} {
				without, err := render(p)
				if err != nil {
					t.Fatal(err)
				}
				if got := photoPixels(t, without); got != 0 {
					t.Errorf("card without a photo has %d photo px", got)
				}
			}
		})
	}
}

func TestCardCountsAgreeInNumber(t *testing.T) {
	one := Data{HasVotes: true, TotalVotes: 1, RatedTorronCount: 1}.toFrame()
	many := Data{HasVotes: true, TotalVotes: 2, RatedTorronCount: 3}.toFrame()
	for _, tc := range []struct{ got, want string }{
		{one.hero.intro, "Després de 1 vot, això és el que has triat."},
		{one.hero.unitBelow, "DE 1 TORRÓ VOTAT"},
		{many.hero.intro, "Després de 2 vots, això és el que has triat."},
		{many.hero.unitBelow, "DE 3 TORRONS VOTATS"},
		{WrappedData{VotesRemaining: 1}.toFrame().empty.sub, "Et falta 1 vot"},
		{RevealData{VotesRemaining: 5}.toFrame().empty.sub, "Et falten 5 vots"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}
