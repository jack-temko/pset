package turn

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/db"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/llm/llmtest"
	"github.com/jackt/pset/internal/step"
	"github.com/jackt/pset/internal/store"
	"github.com/jackt/pset/internal/testx"
)

// picture is a PNG w by h, its left half red and the rest clear.
func picture(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w / 2 {
			img.Set(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	var b bytes.Buffer
	testx.Check(t, png.Encode(&b, img))
	return b.Bytes()
}

func TestAPictureGoesWithItsQuestion(t *testing.T) {
	e := newEnv(t)
	mux := http.NewServeMux()
	e.svc.Routes(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "working.png")
	if err != nil {
		t.Fatal(err)
	}
	testx.Check(t, testx.Err(part.Write(picture(t, 3000, 1500))))
	testx.Check(t, mw.Close())
	resp, err := http.Post(srv.URL+"/api/images", mw.FormDataContentType(), &body)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup.Close(resp.Body)
	var img Image
	testx.Check(t, json.NewDecoder(resp.Body).Decode(&img))
	if resp.StatusCode != http.StatusCreated || img.ID == "" || img.Ratio != 0.5 {
		t.Fatalf("uploaded: %d %+v", resp.StatusCode, img)
	}

	e.model.Script(llmtest.Reply{Text: answered}, llmtest.Reply{Text: answered})
	id := e.must("ask.send", Send{CourseID: "c1", Images: []string{img.ID}}).ID
	got, _ := e.settle(id, step.StateDone)
	if len(got.Images) != 1 || got.Images[0] != img {
		t.Fatalf("the question's pictures %+v", got.Images)
	}
	m := e.chat().Messages
	if ps := m[len(m)-1].Content.Parts(); len(ps) != 1 || ps[0].Type != "image_url" || !strings.HasPrefix(ps[0].ImageURL.URL, "data:image/jpeg;base64,") {
		t.Fatalf("sent %d parts", len(ps))
	}
	// Sent once: it is that question's now.
	if _, err := e.do("ask.send", Send{CourseID: "c1", Question: "x", Images: []string{img.ID}}); !errors.Is(err, errs.Gone) {
		t.Fatalf("sent again with another: %v", err)
	}
	// The next question is told of it, not sent it.
	e.settle(e.ask("And?"), step.StateDone)
	if m := e.chat().Messages; len(m) != 4 || !strings.Contains(words(m[1]), "sent a picture") || len(m[1].Content.Parts()) != 0 {
		t.Fatalf("history sent %+v", m[1])
	}

	// Served, fitted and on white; gone with its question.
	get := func() (int, []byte) {
		t.Helper()
		resp, err := http.Get(srv.URL + "/api/images/" + img.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer cleanup.Close(resp.Body)
		b, err := io.ReadAll(resp.Body)
		testx.Check(t, err)
		return resp.StatusCode, b
	}
	code, raw := get()
	kept, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if _, g, _, _ := kept.At(1900, 500).RGBA(); code != http.StatusOK || kept.Bounds().Dx() != imageSide || kept.Bounds().Dy() != 1000 || g < 0xf000 {
		t.Fatalf("served %d, %v", code, kept.Bounds())
	}
	e.must("ask.clear", Clear{CourseID: "c1"})
	if code, _ := get(); code != http.StatusNotFound {
		t.Fatalf("a cleared question's picture: %d", code)
	}
}

func TestAPictureIsChecked(t *testing.T) {
	e := newEnv(t)
	for name, raw := range map[string][]byte{"empty": nil, "text": []byte("not a picture"), "cut short": picture(t, 40, 40)[:60]} {
		if _, err := e.svc.AddImage(bg, bytes.NewReader(raw)); err == nil || errs.Resolve(err).ID != "turn.not_an_image" {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A header with no picture after it would be "not a picture" if it were
	// decoded: these are refused before that.
	for name, raw := range map[string][]byte{
		"huge": header(t, 60_000, 60_000), "one pixel wide": header(t, 1, 50_000_000), "one pixel high": header(t, 50_000_000, 1),
		"a side over": header(t, maxImageSide+1, 10), "too many pixels": header(t, 10_000, 5_001),
		"heavy": make([]byte, maxImageBytes+1),
	} {
		if _, err := e.svc.AddImage(bg, bytes.NewReader(raw)); err == nil || errs.Resolve(err).ID != "turn.image_too_large" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := e.svc.AddImage(bg, bytes.NewReader(header(t, 10_000, 5_000))); err == nil || errs.Resolve(err).ID != "turn.not_an_image" {
		t.Errorf("at the limit: %v", err)
	}
}

// header is a PNG's header saying it is w by h, and nothing after it.
func header(t *testing.T, w, h uint32) []byte {
	raw := picture(t, 2, 2)[:33]
	binary.BigEndian.PutUint32(raw[16:], w)
	binary.BigEndian.PutUint32(raw[20:], h)
	binary.BigEndian.PutUint32(raw[29:], crc32.ChecksumIEEE(raw[12:29]))
	return raw
}

// The longest picture let through is kept, in its shape, without the room a
// good scaler would take from its full height.
func TestALongPictureIsKept(t *testing.T) {
	e := newEnv(t)
	img, err := e.svc.AddImage(bg, bytes.NewReader(picture(t, 100, maxImageSide)))
	if err != nil {
		t.Fatal(err)
	}
	data, _, err := e.svc.Image(bg, img.ID)
	testx.Check(t, err)
	kept, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r, g, _, _ := kept.At(4, 1000).RGBA()
	_, right, _, _ := kept.At(14, 1000).RGBA()
	if b := kept.Bounds(); b.Dx() != 16 || b.Dy() != imageSide || r < 0xf000 || g > 0x2000 || right < 0xe000 {
		t.Fatalf("kept %v, red %x/%x, white %x", b, r, g, right)
	}
}

// A picture never sent waits a week for its question, then goes.
func TestAPictureNeverSentIsPurged(t *testing.T) {
	e := newEnv(t)
	img, err := e.svc.AddImage(bg, bytes.NewReader(picture(t, 20, 20)))
	if err != nil {
		t.Fatal(err)
	}
	testx.Check(t, e.s.Purge(bg, time.Now()))
	e.write(`UPDATE images SET created_at = ?`, db.At(time.Now().Add(time.Hour-store.Keep)))
	testx.Check(t, e.s.Purge(bg, time.Now()))
	if _, _, err := e.svc.Image(bg, img.ID); err != nil {
		t.Fatalf("purged before its week was up: %v", err)
	}
	e.write(`UPDATE images SET created_at = ?`, db.At(time.Now().Add(-time.Hour-store.Keep)))
	testx.Check(t, e.s.Purge(bg, time.Now()))
	if _, _, err := e.svc.Image(bg, img.ID); !errors.Is(err, errs.Gone) {
		t.Fatalf("a week on: %v", err)
	}
}

// A phone stores a photo on its side and says so; it is kept upright.
func TestAPhotoIsKeptUpright(t *testing.T) {
	// 3 by 2 as stored, each pixel its own shade; by orientation, what the
	// upright picture's first row is.
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for i, shade := range []uint8{1, 2, 3, 4, 5, 6} {
		img.SetRGBA(i%3, i/3, color.RGBA{R: shade, A: 255})
	}
	for o, want := range map[int][]uint8{
		1: {1, 2, 3}, 2: {3, 2, 1}, 3: {6, 5, 4}, 4: {4, 5, 6}, 5: {1, 4}, 6: {4, 1}, 7: {6, 3}, 8: {3, 6},
	} {
		up := upright(img, o)
		var row []uint8
		for x := range up.Rect.Dx() {
			row = append(row, up.RGBAAt(x, 0).R)
		}
		if !bytes.Equal(row, want) {
			t.Errorf("orientation %d: first row %v, want %v", o, row, want)
		}
	}
	var plain bytes.Buffer
	testx.Check(t, jpeg.Encode(&plain, img, nil))
	for _, order := range []binary.AppendByteOrder{binary.BigEndian, binary.LittleEndian} {
		if o := orientation(withOrientation(plain.Bytes(), order, 6)); o != 6 {
			t.Errorf("%v: read orientation %d, want 6", order, o)
		}
	}
	if o := orientation(plain.Bytes()); o != 1 {
		t.Errorf("a JPEG that says nothing: %d", o)
	}
	// A header cut anywhere is read without running past its end.
	whole := withOrientation(plain.Bytes(), binary.BigEndian, 6)
	for n := range 60 {
		orientation(whole[:n])
	}
	kept, err := newEnv(t).svc.AddImage(bg, bytes.NewReader(whole))
	if err != nil || kept.Ratio != 1.5 {
		t.Fatalf("a photo on its side: %+v, %v", kept, err)
	}
}

// withOrientation is a JPEG with an EXIF header giving its orientation.
func withOrientation(raw []byte, order binary.AppendByteOrder, o uint16) []byte {
	tiff := []byte("MM")
	if order == binary.AppendByteOrder(binary.LittleEndian) {
		tiff = []byte("II")
	}
	tiff = order.AppendUint16(tiff, 42)
	tiff = order.AppendUint32(tiff, 8)
	tiff = order.AppendUint16(tiff, 1) // one entry
	tiff = order.AppendUint16(tiff, 0x0112)
	tiff = order.AppendUint16(tiff, 3)
	tiff = order.AppendUint32(tiff, 1)
	tiff = order.AppendUint16(tiff, o)
	tiff = order.AppendUint16(tiff, 0)
	tiff = order.AppendUint32(tiff, 0)
	out := []byte{0xff, 0xd8, 0xff, 0xe1, 0, byte(2 + 6 + len(tiff))}
	out = append(out, "Exif\x00\x00"...)
	out = append(out, tiff...)
	return append(out, raw[2:]...)
}
