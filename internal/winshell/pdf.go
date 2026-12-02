package winshell

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows has no thumbnail handler for PDF unless a reader installs one, so the
// shell gives an icon. Windows.Data.Pdf, part of Windows since 8.1, draws the
// first page instead. It is a WinRT API, called here through its method tables.

var (
	combase = windows.NewLazySystemDLL("combase.dll")
	shcore  = windows.NewLazySystemDLL("shcore.dll")

	procRoGetActivationFactory = combase.NewProc("RoGetActivationFactory")
	procRoActivateInstance     = combase.NewProc("RoActivateInstance")
	procWindowsCreateString    = combase.NewProc("WindowsCreateString")
	procWindowsDeleteString    = combase.NewProc("WindowsDeleteString")

	procCreateRandomAccessStreamOnFile     = shcore.NewProc("CreateRandomAccessStreamOnFile")
	procCreateStreamOverRandomAccessStream = shcore.NewProc("CreateStreamOverRandomAccessStream")
)

var (
	iidPdfDocumentStatics   = windows.GUID{Data1: 0x433A0B5F, Data2: 0xC007, Data3: 0x4788, Data4: [8]byte{0x90, 0xF2, 0x08, 0x14, 0x3D, 0x92, 0x25, 0x99}}
	iidPdfPageRenderOptions = windows.GUID{Data1: 0x3C98056F, Data2: 0xB7CF, Data3: 0x4C29, Data4: [8]byte{0x9A, 0x04, 0x52, 0xD9, 0x02, 0x67, 0xF4, 0x25}}
	iidAsyncInfo            = windows.GUID{Data1: 0x00000036, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidRandomAccessStream   = windows.GUID{Data1: 0x905A0FE1, Data2: 0xBC53, Data3: 0x11DF, Data4: [8]byte{0x8C, 0x49, 0x00, 0x1E, 0x4F, 0xC6, 0x86, 0xDA}}
	iidStream               = windows.GUID{Data1: 0x0000000C, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	errPdfTimeout           = errors.New("pdf: timed out")
	errPdfFailed            = errors.New("pdf: could not be read")
)

// Method indexes. WinRT interfaces start after the six of IInspectable.
const (
	pdfStaticsLoadFromStreamAsync = 8
	pdfDocumentGetPage            = 6
	pdfPageRenderWithOptions      = 7
	pdfPageGetSize                = 10
	renderOptionsPutWidth         = 9
	renderOptionsPutHeight        = 11
	asyncInfoGetStatus            = 7
	asyncOperationGetResults      = 8
	streamRead                    = 3
	streamSeek                    = 5
)

// pdfWait limits how long one page may take; a broken file must not hold a
// thread of the pool.
const pdfWait = 15 * time.Second

// IsPDF tells whether a path names a PDF file.
func IsPDF(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".pdf")
}

// PDFThumbnail draws the first page of a PDF so that its longer side is size
// pixels, on white, as a JPEG.
func (p *Pool) PDFThumbnail(path string, size int) (Image, error) {
	size = min(max(size, 16), MaxImageSize)
	var (
		data          []byte
		width, height int
		err           error
	)
	p.Do(func() { data, width, height, err = renderPDFPage(path, size) })
	if err != nil {
		return Image{}, err
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return Image{}, err
	}
	// Pages without a background are transparent; paper is white.
	canvas := image.NewRGBA(decoded.Bounds())
	draw.Draw(canvas, canvas.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(canvas, canvas.Bounds(), decoded, decoded.Bounds().Min, draw.Over)
	// Windows scales the page by the display's DPI, so it can come larger.
	if canvas.Rect.Dx() > width || canvas.Rect.Dy() > height {
		canvas = shrink(canvas, width, height)
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, canvas, &jpeg.Options{Quality: 85}); err != nil {
		return Image{}, err
	}
	return Image{Data: out.Bytes(), ContentType: "image/jpeg"}, nil
}

func hstring(s string) (uintptr, error) {
	text, err := windows.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var h uintptr
	hr, _, _ := procWindowsCreateString.Call(uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)-1), uintptr(unsafe.Pointer(&h)))
	return h, failed(hr)
}

func deleteHString(h uintptr) {
	if h != 0 {
		procWindowsDeleteString.Call(h)
	}
}

// awaitResult waits for a WinRT async operation and returns its result, or
// nothing for an action.
func awaitResult(operation comObject, hasResult bool) (comObject, error) {
	info, ok := operation.queryInterface(&iidAsyncInfo)
	if !ok {
		return 0, errPdfFailed
	}
	defer info.release()
	deadline := time.Now().Add(pdfWait)
	for {
		var status int32
		if err := failed(info.call(asyncInfoGetStatus, uintptr(unsafe.Pointer(&status)))); err != nil {
			return 0, err
		}
		switch status {
		case 0: // Started
			if time.Now().After(deadline) {
				info.call(9) // Cancel
				return 0, errPdfTimeout
			}
			time.Sleep(5 * time.Millisecond)
			continue
		case 1: // Completed
		default: // Canceled or Error
			return 0, errPdfFailed
		}
		break
	}
	if !hasResult {
		return 0, nil
	}
	var result comObject
	if err := failed(operation.call(asyncOperationGetResults, uintptr(unsafe.Pointer(&result)))); err != nil {
		return 0, err
	}
	return result, nil
}

func renderPDFPage(path string, size int) (data []byte, width, height int, err error) {
	className, err := hstring("Windows.Data.Pdf.PdfDocument")
	if err != nil {
		return nil, 0, 0, err
	}
	defer deleteHString(className)
	var statics comObject
	if err := failed2(procRoGetActivationFactory.Call(className, uintptr(unsafe.Pointer(&iidPdfDocumentStatics)), uintptr(unsafe.Pointer(&statics)))); err != nil {
		return nil, 0, 0, err
	}
	defer statics.release()

	var input comObject
	if err := failed2(procCreateRandomAccessStreamOnFile.Call(
		uintptr(unsafe.Pointer(utf16Ptr(path))), 0, // Read
		uintptr(unsafe.Pointer(&iidRandomAccessStream)), uintptr(unsafe.Pointer(&input)),
	)); err != nil {
		return nil, 0, 0, err
	}
	defer input.release()

	var loading comObject
	if err := failed(statics.call(pdfStaticsLoadFromStreamAsync, uintptr(input), uintptr(unsafe.Pointer(&loading)))); err != nil {
		return nil, 0, 0, err
	}
	defer loading.release()
	document, err := awaitResult(loading, true)
	if err != nil {
		return nil, 0, 0, err
	}
	defer document.release()

	var page comObject
	if err := failed(document.call(pdfDocumentGetPage, 0, uintptr(unsafe.Pointer(&page)))); err != nil || page == 0 {
		return nil, 0, 0, errPdfFailed
	}
	defer page.release()

	var pageSize struct{ Width, Height float32 }
	if err := failed(page.call(pdfPageGetSize, uintptr(unsafe.Pointer(&pageSize)))); err != nil {
		return nil, 0, 0, err
	}
	if pageSize.Width <= 0 || pageSize.Height <= 0 {
		return nil, 0, 0, errPdfFailed
	}
	scale := float64(size) / math.Max(float64(pageSize.Width), float64(pageSize.Height))
	width = max(1, int(math.Round(float64(pageSize.Width)*scale)))
	height = max(1, int(math.Round(float64(pageSize.Height)*scale)))

	optionsName, err := hstring("Windows.Data.Pdf.PdfPageRenderOptions")
	if err != nil {
		return nil, 0, 0, err
	}
	defer deleteHString(optionsName)
	var inspectable comObject
	if err := failed2(procRoActivateInstance.Call(optionsName, uintptr(unsafe.Pointer(&inspectable)))); err != nil {
		return nil, 0, 0, err
	}
	defer inspectable.release()
	options, ok := inspectable.queryInterface(&iidPdfPageRenderOptions)
	if !ok {
		return nil, 0, 0, errPdfFailed
	}
	defer options.release()
	options.call(renderOptionsPutWidth, uintptr(uint32(width)))
	options.call(renderOptionsPutHeight, uintptr(uint32(height)))

	// The page is drawn as PNG into a WinRT memory stream, which is read back
	// through a classic IStream over it.
	streamName, err := hstring("Windows.Storage.Streams.InMemoryRandomAccessStream")
	if err != nil {
		return nil, 0, 0, err
	}
	defer deleteHString(streamName)
	var stream comObject
	if err := failed2(procRoActivateInstance.Call(streamName, uintptr(unsafe.Pointer(&stream)))); err != nil {
		return nil, 0, 0, err
	}
	defer stream.release()
	output, ok := stream.queryInterface(&iidRandomAccessStream)
	if !ok {
		return nil, 0, 0, errPdfFailed
	}
	defer output.release()

	var rendering comObject
	if err := failed(page.call(pdfPageRenderWithOptions, uintptr(output), uintptr(options), uintptr(unsafe.Pointer(&rendering)))); err != nil {
		return nil, 0, 0, err
	}
	defer rendering.release()
	if _, err := awaitResult(rendering, false); err != nil {
		return nil, 0, 0, err
	}

	var memory comObject
	if err := failed2(procCreateStreamOverRandomAccessStream.Call(
		uintptr(output), uintptr(unsafe.Pointer(&iidStream)), uintptr(unsafe.Pointer(&memory)),
	)); err != nil {
		return nil, 0, 0, err
	}
	defer memory.release()
	var length uint64
	if err := failed(memory.call(streamSeek, 0, 2, uintptr(unsafe.Pointer(&length)))); err != nil { // STREAM_SEEK_END
		return nil, 0, 0, err
	}
	if length == 0 || length > 64<<20 {
		return nil, 0, 0, errPdfFailed
	}
	if err := failed(memory.call(streamSeek, 0, 0, 0)); err != nil { // STREAM_SEEK_SET
		return nil, 0, 0, err
	}
	data = make([]byte, length)
	var read uint32
	if err := failed(memory.call(streamRead, uintptr(unsafe.Pointer(&data[0])), uintptr(length), uintptr(unsafe.Pointer(&read)))); err != nil {
		return nil, 0, 0, err
	}
	return data[:read], width, height, nil
}

// failed2 checks the HRESULT of a proc call.
func failed2(hr, _ uintptr, _ error) error {
	return failed(hr)
}

// shrink scales a picture down to width by height, averaging the pixels each
// new one covers.
func shrink(source *image.RGBA, width, height int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	sw, sh := source.Rect.Dx(), source.Rect.Dy()
	for y := range height {
		y0, y1 := y*sh/height, max((y+1)*sh/height, y*sh/height+1)
		for x := range width {
			x0, x1 := x*sw/width, max((x+1)*sw/width, x*sw/width+1)
			var r, g, b, a, n int
			for sy := y0; sy < y1; sy++ {
				row := source.Pix[sy*source.Stride:]
				for sx := x0; sx < x1; sx++ {
					pixel := row[sx*4 : sx*4+4]
					r += int(pixel[0])
					g += int(pixel[1])
					b += int(pixel[2])
					a += int(pixel[3])
					n++
				}
			}
			i := y*out.Stride + x*4
			out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = uint8(r/n), uint8(g/n), uint8(b/n), uint8(a/n)
		}
	}
	return out
}
