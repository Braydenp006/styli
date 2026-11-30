package inkdraw

import (
	"bytes"
	"context"
	"fmt"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// Source is a page of an original PDF to go under a page of the picture.
type Source struct {
	PDF  []byte // the whole PDF, as it was imported
	Page int    // counted from 1
}

// Underlay puts under each page of base (the file PDF.Bytes made, counted from 1) the page of an original PDF that it
// names. The original page stays a real PDF page (vector, text you can select); the ink is over it. Pages not named are
// left as they are.
func Underlay(base []byte, under map[int]Source) ([]byte, error) {
	if len(under) == 0 {
		return base, nil
	}
	ctx := context.Background()
	marks := map[int]*model.Watermark{}
	for page, src := range under {
		// Its own size, in the middle of the page: the page of the ink was made as big as this one.
		wm, err := api.PDFWatermarkForReadSeeker(ctx, bytes.NewReader(src.PDF), src.Page, "scalefactor:1 abs, position:c, rotation:0, opacity:1", false, false, types.POINTS)
		if err != nil {
			return nil, fmt.Errorf("the original PDF for page %d: %w", page, err)
		}
		marks[page] = wm
	}
	var out bytes.Buffer
	if err := api.AddWatermarksMap(ctx, bytes.NewReader(base), &out, marks, model.NewDefaultConfiguration()); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
