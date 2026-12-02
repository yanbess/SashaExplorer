package winshell

import (
	"bytes"
	"fmt"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// writePDF writes a one-page PDF, A4 portrait, with a black square on it.
func writePDF(t *testing.T, path string) {
	t.Helper()
	content := "0 0 0 rg 100 400 300 300 re f"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
	}
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A PDF gets a picture of its first page, sized to fit, not an icon.
func TestPDFThumbnail(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "page.pdf")
	writePDF(t, path)

	pool := NewPool(1)
	thumb, err := pool.Thumbnail(path, 256)
	if err != nil || thumb.Fallback || thumb.ContentType != "image/jpeg" {
		t.Fatalf("fallback=%v type=%q err=%v", thumb.Fallback, thumb.ContentType, err)
	}
	picture, err := jpeg.Decode(bytes.NewReader(thumb.Data))
	if err != nil {
		t.Fatal(err)
	}
	bounds := picture.Bounds()
	if bounds.Dy() != 256 || bounds.Dx() < 175 || bounds.Dx() > 185 {
		t.Errorf("size %v", bounds)
	}
	// White paper at the corner, the black square in the middle.
	if r, _, _, _ := picture.At(2, 2).RGBA(); r < 0xf000 {
		t.Errorf("corner is not white: %x", r)
	}
	if r, _, _, _ := picture.At(bounds.Dx()/2, bounds.Dy()/2).RGBA(); r > 0x2000 {
		t.Errorf("middle is not black: %x", r)
	}

	broken := filepath.Join(dir, "broken.pdf")
	os.WriteFile(broken, []byte("not a pdf"), 0o644)
	if _, err := pool.PDFThumbnail(broken, 256); err == nil {
		t.Error("broken file gave a picture")
	}
}
