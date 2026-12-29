package history

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
	"uuid"

	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp"
)

const (
	previewMaxPixels = 900
	// Decoding takes four bytes a pixel; this allows any camera's photo and stops decompression bombs.
	maxPixels = 200_000_000
)

// SaveImage keeps a copied image in dir and makes its preview. PNG, JPEG, HEIC and
// GIF data stays as copied; other formats, mostly TIFF and BMP, become PNG.
func SaveImage(data []byte, dir string) (*Attachment, error) {
	img, format, err := decodeImage(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	ext := map[string]string{"png": ".png", "jpeg": ".jpg", "gif": ".gif", "heic": ".heic"}[format]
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
	img, err := ReadImage(path)
	if err != nil {
		return nil, err
	}
	return savePreview(img, dir)
}

func ReadImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := decodeImage(f)
	return img, err
}

var magick = "magick"

func decodeImage(r io.ReadSeeker) (image.Image, string, error) {
	format, err := checkImage(r)
	if _, seekErr := r.Seek(0, io.SeekStart); seekErr != nil {
		return nil, "", seekErr
	}
	if errors.Is(err, image.ErrFormat) {
		var header [12]byte
		if _, e := io.ReadFull(r, header[:]); e == nil && string(header[4:8]) == "ftyp" {
			switch string(header[8:]) {
			case "heic", "heix", "hevc", "hevx", "mif1", "msf1":
				img, err := decodeHEIC(io.MultiReader(bytes.NewReader(header[:]), r))
				return img, "heic", err
			}
		}
	}
	if err != nil {
		return nil, "", err
	}
	img, err := imaging.Decode(r, imaging.AutoOrientation(true))
	return img, format, err
}

func decodeHEIC(r io.Reader) (image.Image, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Force the input coder and only decode the first image, never a clipboard-provided filename.
	cmd := exec.CommandContext(ctx, magick, "-limit", "disk", "0", "-limit", "memory", "512MiB", "heic:-[0]", "-auto-orient", "png32:-")
	cmd.Stdin = r
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	var header bytes.Buffer
	_, err = checkImage(io.TeeReader(out, &header))
	var img image.Image
	if err == nil {
		img, err = png.Decode(io.MultiReader(&header, out))
	}
	if err != nil {
		cancel()
	}
	return img, errors.Join(err, cmd.Wait())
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
