package browser

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"github.com/playwright-community/playwright-go"
	"image/png"
	"net/url"
	"strings"
)

var errVisibleQRCodeNotReady = errors.New("visible official QR code is not ready")

func captureVisibleQRCode(page playwright.Page) ([]byte, string, error) {
	container := page.Locator("#animate_qrcode_container")
	visible, err := container.IsVisible()
	if err != nil || !visible {
		return nil, "", errVisibleQRCodeNotReady
	}
	if images, extractErr := extractVisibleQRCodeImages(container); extractErr == nil {
		for _, image := range images {
			if link, decodeErr := decodeVisibleQRCode(image); decodeErr == nil {
				return image, link, nil
			}
		}
	}
	return nil, "", errVisibleQRCodeNotReady
}

func extractVisibleQRCodeImages(container playwright.Locator) ([][]byte, error) {
	value, err := container.Evaluate(`async node => {
    const visible = element => {
      const rect = element.getBoundingClientRect();
      const style = getComputedStyle(element);
      return rect.width >= 80 && rect.height >= 80 &&
        rect.width / rect.height >= 0.75 && rect.width / rect.height <= 1.25 &&
        style.display !== 'none' && style.visibility !== 'hidden' && Number(style.opacity) > 0;
    };
    const candidates = [node, ...node.querySelectorAll('canvas, img')]
      .filter(element => (element instanceof HTMLCanvasElement || element instanceof HTMLImageElement) && visible(element))
      .sort((left, right) => {
        const a = left.getBoundingClientRect(), b = right.getBoundingClientRect();
        return b.width * b.height - a.width * a.height;
      });
    const results = [];
    for (const element of candidates) {
      try {
        if (element instanceof HTMLImageElement && (element.currentSrc || element.src).startsWith('data:image/')) {
          results.push(element.currentSrc || element.src);
          continue;
        }
        const width = element instanceof HTMLCanvasElement ? element.width : element.naturalWidth;
        const height = element instanceof HTMLCanvasElement ? element.height : element.naturalHeight;
        if (!width || !height) continue;
        if (element instanceof HTMLCanvasElement) {
          results.push(element.toDataURL('image/png'));
          continue;
        }
        const canvas = document.createElement('canvas');
        canvas.width = width;
        canvas.height = height;
        const context = canvas.getContext('2d');
        if (!context) continue;
        context.drawImage(element, 0, 0, width, height);
        results.push(canvas.toDataURL('image/png'));
      } catch {
        // Cross-origin images cannot be read; keep waiting for an accessible official QR image.
      }
    }
    return results;
  }`, nil)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var encoded []string
	if err = json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	images := make([][]byte, 0, len(encoded))
	for _, dataURL := range encoded {
		comma := strings.IndexByte(dataURL, ',')
		if comma < 0 || !strings.Contains(dataURL[:comma], ";base64") {
			continue
		}
		image, decodeErr := base64.StdEncoding.DecodeString(dataURL[comma+1:])
		if decodeErr == nil && len(image) > 0 {
			images = append(images, image)
		}
	}
	if len(images) == 0 {
		return nil, errVisibleQRCodeNotReady
	}
	return images, nil
}

func decodeVisibleQRCode(data []byte) (string, error) {
	image, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	bitmap, err := gozxing.NewBinaryBitmapFromImage(image)
	if err != nil {
		return "", err
	}
	result, err := qrcode.NewQRCodeReader().Decode(bitmap, map[gozxing.DecodeHintType]interface{}{
		gozxing.DecodeHintType_TRY_HARDER: true,
	})
	if err != nil {
		return "", err
	}
	link := strings.TrimSpace(result.GetText())
	if !isVisibleDouyinQRCodeLink(link) {
		return "", errors.New("QR code does not contain a Douyin short login link")
	}
	return link, nil
}

func isVisibleDouyinQRCodeLink(link string) bool {
	parsed, err := url.Parse(strings.TrimSpace(link))
	return err == nil && parsed.Scheme == "https" && parsed.User == nil && parsed.Port() == "" &&
		parsed.Hostname() == "v.douyin.com" && parsed.Path != "" && parsed.Path != "/"
}
