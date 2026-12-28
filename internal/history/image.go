package history

import (
	"bytes"
	"errors"
	"image"
	"io"
	"os"
	"path/filepath"
	"uuid"

	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp"
)

const (
	previewMaxPixels = 900
	// Decoding takes four bytes a pixel; this allows any camera's photo and stops decompression bombs.
	maxPixels = 200_000_000
)

// SaveImage keeps a copied image in dir and makes its preview. PNG, JPEG and
// GIF data stays as copied; other formats, mostly TIFF and BMP, become PNG.
func SaveImage(data []byte, dir string) (*Attachment, error) {
	format, err := checkImage(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	img, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return nil, err
	}
	ext := map[string]string{"png": ".png", "jpeg": ".jpg", "gif": ".gif"}[format]
	if ext == "" {
		var out bytes.Buffer
		if err := imaging.Encode(&out, img, imaging.PNG); err != nil {
			return nil, err
		}
		data, ext = out.Bytes(), ".png"
	}
	a, err := savePreview(img, dir)
	if err != nil {
		return nil, err
	}
	a.OriginalAssetPath = a.AssetPath[:len(a.AssetPath)-len(".png")] + "-original" + ext
	if err := WriteFile(a.OriginalAssetPath, data); err != nil {
		return nil, errors.Join(err, removeAssets(a))
	}
	return a, nil
}

// PreviewImageFile makes the preview of an image file, which stays where it is.
func PreviewImageFile(path, dir string) (*Attachment, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if _, err := checkImage(f); err != nil {
		return nil, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	img, err := imaging.Decode(f, imaging.AutoOrientation(true))
	if err != nil {
		return nil, err
	}
	return savePreview(img, dir)
}

func checkImage(r io.Reader) (format string, err error) {
	config, format, err := image.DecodeConfig(r)
	if err == nil && (config.Width <= 0 || config.Height <= 0 || config.Width > maxPixels/config.Height) {
		err = errors.New("image is too large")
	}
	return format, err
}

func savePreview(img image.Image, dir string) (*Attachment, error) {
	size := img.Bounds().Size()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := imaging.Encode(&out, imaging.Fit(img, previewMaxPixels, previewMaxPixels, imaging.Linear), imaging.PNG); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, uuid.New().String()+".png")
	if err := WriteFile(path, out.Bytes()); err != nil {
		return nil, err
	}
	return &Attachment{PreviewKind: Image, AssetPath: path, ImageWidth: size.X, ImageHeight: size.Y}, nil
}
