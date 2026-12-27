package pointshub

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRewardUploadOptionsAllowLargeAndCompress(t *testing.T) {
	opts := rewardUploadOptions()
	if opts.MaxSize != 20<<20 {
		t.Fatalf("MaxSize = %d, want 20MB", opts.MaxSize)
	}
	if !opts.ImageCompress {
		t.Fatal("ImageCompress = false, want true")
	}
	if opts.ImageMaxEdge != 2048 || opts.ImageQuality != 82 {
		t.Fatalf("compress opts = edge %d quality %d, want edge 2048 quality 82", opts.ImageMaxEdge, opts.ImageQuality)
	}
}

func TestRewardUploadAcceptsLargePhotoAndCompresses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()

	// 生成 4000x3000 的高细节 JPEG（超过旧的 2MB 限制），模拟手机大图。
	src := image.NewRGBA(image.Rect(0, 0, 4000, 3000))
	for y := 0; y < 3000; y++ {
		for x := 0; x < 4000; x++ {
			src.SetRGBA(x, y, color.RGBA{
				R: uint8((x*7 + y*13) % 256),
				G: uint8((x*11 + y*5) % 256),
				B: uint8((x*3 + y*17) % 256),
				A: 255,
			})
		}
	}
	var original bytes.Buffer
	if err := jpeg.Encode(&original, src, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatalf("encode source jpeg: %v", err)
	}
	if original.Len() <= 2<<20 {
		t.Fatalf("test source is only %d bytes, want > 2MB", original.Len())
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "phone-photo.jpg")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(original.Bytes()); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	router := gin.New()
	router.POST("/upload", rewardUploadHandler(dir))
	req := httptest.NewRequest(http.MethodPost, "/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Code int `json:"code"`
		Data struct {
			Path string `json:"path"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
	if payload.Code != 0 || !strings.HasPrefix(payload.Data.Path, "/uploads/") {
		t.Fatalf("unexpected response: %s", rec.Body.String())
	}

	savedPath := filepath.Join(dir, strings.TrimPrefix(payload.Data.Path, "/uploads/"))
	saved, err := os.ReadFile(savedPath)
	if err != nil {
		t.Fatalf("read saved image: %v", err)
	}
	if len(saved) >= original.Len() {
		t.Fatalf("saved image %d bytes not smaller than original %d bytes", len(saved), original.Len())
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(saved))
	if err != nil {
		t.Fatalf("saved file is not readable jpeg: %v", err)
	}
	if cfg.Width > 2048 || cfg.Height > 2048 {
		t.Fatalf("saved image %dx%d exceeds 2048 edge", cfg.Width, cfg.Height)
	}
}
