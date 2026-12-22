package agent

import (
	"app/services/runtimeoptions"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Local, opt-in OCR. Fixed binaries and argument lists, no shell. Only one
// upload executes OCR at a time and the per-file page/time budgets are bounded.
var pdfPages = regexp.MustCompile("(?m)^Pages:[ \\t]+([0-9]+)")
var ocrSlot = make(chan struct{}, 1)

func OCRPDF(ctx context.Context, raw []byte) (string, error) {
	if runtimeoptions.Get("CHICHI_DOCUMENT_OCR") != "true" {
		return "", errors.New("scanned PDF: enable CHICHI_DOCUMENT_OCR and install Poppler/Tesseract")
	}
	select {
	case ocrSlot <- struct{}{}:
		defer func() { <-ocrSlot }()
	default:
		return "", errors.New("OCR busy; retry later")
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	lang := runtimeoptions.Get("CHICHI_OCR_LANGUAGE")
	if lang == "" {
		lang = "eng"
	}
	if !regexp.MustCompile("^[a-z]{3}(\\+[a-z]{3}){0,2}$").MatchString(lang) {
		return "", errors.New("invalid OCR language")
	}
	for _, name := range []string{"pdfinfo", "pdftoppm", "tesseract"} {
		if _, e := exec.LookPath(name); e != nil {
			return "", errors.New("OCR needs pdfinfo, pdftoppm and tesseract on PATH")
		}
	}
	dir, e := os.MkdirTemp("", "chichi-ocr-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(dir)
	pdf := filepath.Join(dir, "source.pdf")
	if e = os.WriteFile(pdf, raw, 0600); e != nil {
		return "", e
	}
	var info limitedDocumentWriter
	cmd := exec.CommandContext(ctx, "pdfinfo", pdf)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.Stdout = &info
	if e = cmd.Run(); e != nil {
		return "", errors.New("PDF inspection failed")
	}
	m := pdfPages.FindStringSubmatch(info.b.String())
	if len(m) != 2 {
		return "", errors.New("PDF page count unavailable")
	}
	pages, e := strconv.Atoi(m[1])
	if e != nil || pages < 1 || pages > 20 {
		return "", errors.New("OCR limited to 20 pages per file; split larger scans")
	}
	var text limitedDocumentWriter
	for p := 1; p <= pages; p++ {
		prefix := filepath.Join(dir, "page")
		num := strconv.Itoa(p)
		cmd = exec.CommandContext(ctx, "pdftoppm", "-f", num, "-l", num, "-singlefile", "-scale-to", "1800", "-png", pdf, prefix)
		if e = cmd.Run(); e != nil {
			return "", errors.New("PDF rasterization failed")
		}
		image := prefix + ".png"
		var page limitedDocumentWriter
		cmd = exec.CommandContext(ctx, "tesseract", image, "stdout", "-l", lang, "--psm", "3")
		cmd.Env = append(os.Environ(), "OMP_THREAD_LIMIT=1")
		cmd.Stdout = &page
		e = cmd.Run()
		_ = os.Remove(image)
		if e != nil {
			return "", errors.New("OCR failed; verify installed language data")
		}
		if _, e = fmt.Fprintf(&text, "\n[Page %d]\n%s\n", p, strings.TrimSpace(page.b.String())); e != nil {
			return "", e
		}
	}
	if len(bytes.TrimSpace(text.b.Bytes())) == 0 {
		return "", errors.New("OCR returned no text")
	}
	return text.b.String(), nil
}
