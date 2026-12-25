package turn

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif" // a picture may be one
	"image/jpeg"
	_ "image/png" // a pasted screenshot is one
	"io"
	"net/http"

	"github.com/google/uuid"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // a picture saved off a web page often is one

	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/httpx"
	"github.com/jackt/pset/internal/store"
)

// What a picture may be, and how it is kept: as a JPEG no longer than
// imageSide on its long side, which is as much as the model sees.
const (
	maxImages      = 6
	maxImageBytes  = 20 << 20
	maxImagePixels = 50_000_000
	imageSide      = 2000
)

// AddImage keeps a picture for a question not yet sent: upright, on white,
// as a JPEG. One never sent goes after a day (the store's purge).
func (s *Service) AddImage(ctx context.Context, r io.Reader) (Image, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxImageBytes+1))
	if err != nil {
		return Image{}, httpx.UploadCut.Wrap(err).OnField("file")
	}
	if len(raw) > maxImageBytes {
		return Image{}, imageTooLarge.New().OnField("file")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width == 0 || cfg.Height == 0 {
		return Image{}, notAnImage.Wrap(err).OnField("file")
	}
	// Looked at before it is decoded: a small file can hold a huge picture.
	if cfg.Width*cfg.Height > maxImagePixels {
		return Image{}, imageTooLarge.New().OnField("file")
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return Image{}, notAnImage.Wrap(err).OnField("file")
	}
	img = upright(fit(img), orientation(raw))
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 88}); err != nil {
		return Image{}, notAnImage.Wrap(err).OnField("file")
	}
	b := img.Bounds()
	kept := Image{ID: uuid.NewString(), Ratio: float64(b.Dy()) / float64(b.Dx())}
	err = s.c.Store.Write(ctx, change.ActorPSet, "", func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO images (id, type, ratio, data, created_at) VALUES (?, 'image/jpeg', ?, ?, ?)`,
			kept.ID, kept.Ratio, out.Bytes(), db.Now())
		return errs.Database.Of(err)
	})
	return kept, err
}

// fit is img on white, no longer than imageSide on its long side.
func fit(img image.Image) *image.RGBA {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if long := max(w, h); long > imageSide {
		w, h = max(1, w*imageSide/long), max(1, h*imageSide/long)
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	xdraw.CatmullRom.Scale(out, out.Bounds(), img, b, draw.Over, nil)
	return out
}

// upright turns a picture the way its EXIF orientation says it was held (1
// to 8): a phone's photo of a page is often stored on its side, and a model
// reads the pixels as they lie.
func upright(img *image.RGBA, o int) *image.RGBA {
	if o < 2 || o > 8 {
		return img
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	size := image.Rect(0, 0, w, h)
	if o >= 5 {
		size = image.Rect(0, 0, h, w)
	}
	out := image.NewRGBA(size)
	for y := range h {
		for x := range w {
			var tx, ty int
			switch o {
			case 2: // mirrored
				tx, ty = w-1-x, y
			case 3: // upside down
				tx, ty = w-1-x, h-1-y
			case 4: // flipped
				tx, ty = x, h-1-y
			case 5: // mirrored, on its side
				tx, ty = y, x
			case 6: // a quarter turn clockwise puts it right
				tx, ty = h-1-y, x
			case 7: // mirrored, on its other side
				tx, ty = h-1-y, w-1-x
			case 8: // a quarter turn counterclockwise
				tx, ty = y, w-1-x
			}
			out.SetRGBA(tx, ty, img.RGBAAt(x, y))
		}
	}
	return out
}

// orientation is a JPEG's EXIF orientation, 1 when it has none.
func orientation(raw []byte) int {
	if len(raw) < 4 || raw[0] != 0xff || raw[1] != 0xd8 {
		return 1
	}
	for at := 2; at+4 <= len(raw) && raw[at] == 0xff; {
		marker, n := raw[at+1], int(binary.BigEndian.Uint16(raw[at+2:]))
		if marker == 0xda || n < 2 || at+2+n > len(raw) {
			return 1 // the picture itself, or a broken header
		}
		seg := raw[at+4 : at+2+n]
		at += 2 + n
		if marker != 0xe1 || !bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
			continue
		}
		tiff := seg[6:]
		var order binary.ByteOrder = binary.LittleEndian
		if bytes.HasPrefix(tiff, []byte("MM")) {
			order = binary.BigEndian
		}
		if len(tiff) < 8 {
			return 1
		}
		dir := int(order.Uint32(tiff[4:]))
		if dir < 8 || dir+2 > len(tiff) {
			return 1
		}
		for i := range int(order.Uint16(tiff[dir:])) {
			e := dir + 2 + 12*i
			if e+12 > len(tiff) {
				return 1
			}
			if order.Uint16(tiff[e:]) == 0x0112 {
				return int(order.Uint16(tiff[e+8:]))
			}
		}
		return 1
	}
	return 1
}

// Image is a picture's bytes and type: one not sent yet, or one whose
// question is still there.
func (s *Service) Image(ctx context.Context, id string) (data []byte, typ string, err error) {
	err = s.c.Store.DB.QueryRowContext(ctx, `SELECT data, type FROM images WHERE id = ? AND (turn_id IS NULL OR `+
		store.Visible(change.ResourceTurn, "images.turn_id")+`)`, id).Scan(&data, &typ)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", errs.Gone.New("thing", "picture")
	}
	return data, typ, errs.Database.Of(err)
}

// imagesOf is a turn's pictures, in order.
func (s *Service) imagesOf(ctx context.Context, turnID string) ([]Image, error) {
	rows, err := s.c.Store.DB.QueryContext(ctx, `SELECT id, ratio FROM images WHERE turn_id = ? ORDER BY position`, turnID)
	if err != nil {
		return nil, errs.Database.Wrap(err)
	}
	defer cleanup.Close(rows)
	out := []Image{}
	for rows.Next() {
		var i Image
		if err := rows.Scan(&i.ID, &i.Ratio); err != nil {
			return nil, errs.Database.Wrap(err)
		}
		out = append(out, i)
	}
	return out, errs.Database.Of(rows.Err())
}

// dataURL is a picture as a model is sent it.
func dataURL(data []byte, typ string) string {
	return "data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(data)
}

func (s *Service) imageRoutes(mux *http.ServeMux) {
	// Multipart, one file: a picture pasted or dropped into the composer,
	// kept a day until its question is sent.
	mux.HandleFunc("POST /api/images", httpx.H(func(w http.ResponseWriter, r *http.Request) error {
		mr, err := r.MultipartReader()
		if err != nil {
			return httpx.NotMultipart.New().OnField("file")
		}
		for {
			part, err := mr.NextPart()
			if errors.Is(err, io.EOF) {
				return httpx.NoFile.New().OnField("file")
			}
			if err != nil {
				return httpx.UploadCut.Wrap(err).OnField("file")
			}
			if part.FormName() != "file" {
				continue
			}
			img, err := s.AddImage(r.Context(), part)
			if err != nil {
				return err
			}
			httpx.JSON(w, http.StatusCreated, img)
			return nil
		}
	}))
	mux.HandleFunc("GET /api/images/{id}", httpx.H(func(w http.ResponseWriter, r *http.Request) error {
		data, typ, err := s.Image(r.Context(), r.PathValue("id"))
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", typ)
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		httpx.Write(w, data)
		return nil
	}))
}
