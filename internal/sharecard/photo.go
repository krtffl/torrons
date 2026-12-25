package sharecard

import (
	"bytes"
	"image"
	_ "image/jpeg" // product photos are JPEG or PNG
	_ "image/png"

	"golang.org/x/image/draw"
)

// decodePhoto decodes an encoded product photo, or returns nil when there is
// none or it isn't a raster image (products without a photo use an SVG
// drawing). It runs during the render, so callers' render slots also bound
// the decoding work.
func decodePhoto(encoded []byte) image.Image {
	if len(encoded) == 0 {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(encoded))
	if err != nil || img.Bounds().Empty() {
		return nil
	}
	return img
}

// containRect returns the largest rectangle with src's aspect ratio that
// fits inside box, centered in it.
func containRect(box image.Rectangle, src image.Point) image.Rectangle {
	w, h := box.Dx(), box.Dx()*src.Y/src.X
	if h > box.Dy() {
		w, h = box.Dy()*src.X/src.Y, box.Dy()
	}
	x := box.Min.X + (box.Dx()-w)/2
	y := box.Min.Y + (box.Dy()-h)/2
	return image.Rect(x, y, x+w, y+h)
}

// drawPhotoContained scales photo to fit whole inside box: pack shots carry
// the brand and flavour near their edges, so they are never cropped.
func drawPhotoContained(dst *image.RGBA, box image.Rectangle, photo image.Image) {
	b := photo.Bounds()
	draw.CatmullRom.Scale(dst, containRect(box, b.Size()), photo, b, draw.Over, nil)
}
