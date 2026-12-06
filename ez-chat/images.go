package main

// The alert box's background picture: one uploaded image, kept as
// images/alert-background.<ext> next to ez-chat.json.

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

const maxImageBytes = 10 << 20

var imageTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp"}

// imageExt recognises PNG, JPEG, GIF and WebP by their first bytes; "" if it's none of them.
func imageExt(b []byte) string {
	switch {
	case len(b) >= 8 && bytes.Equal(b[:8], []byte("\x89PNG\r\n\x1a\n")):
		return ".png"
	case len(b) >= 3 && bytes.Equal(b[:3], []byte{0xFF, 0xD8, 0xFF}):
		return ".jpg"
	case len(b) >= 6 && (bytes.Equal(b[:6], []byte("GIF87a")) || bytes.Equal(b[:6], []byte("GIF89a"))):
		return ".gif"
	case len(b) >= 12 && bytes.Equal(b[:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")):
		return ".webp"
	}
	return ""
}

func (a *App) imagesDir() string { return filepath.Join(filepath.Dir(a.cfgPath), "images") }

const alertImageName = "alert-background"

func (a *App) alertImage() (path, ext string, mod int64, ok bool) {
	for e := range imageTypes {
		p := filepath.Join(a.imagesDir(), alertImageName+e)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, e, st.ModTime().UnixMilli(), true
		}
	}
	return "", "", 0, false
}

func (a *App) removeAlertImage() {
	for e := range imageTypes {
		_ = os.Remove(filepath.Join(a.imagesDir(), alertImageName+e))
	}
}

func addImageRoutes(mux *http.ServeMux, app *App) {
	// Upload (POST, the file as the body) or remove (DELETE) the background picture.
	// Takes effect at once: open alert boxes are told to reload their style.
	mux.HandleFunc("/api/alert-image", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "POST":
			b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxImageBytes))
			if err != nil {
				http.Error(w, "Pictures can be up to 10 MB", 413)
				return
			}
			ext := imageExt(b)
			if ext == "" {
				http.Error(w, "Please use a PNG, JPG, GIF or WebP picture", 415)
				return
			}
			if err := os.MkdirAll(app.imagesDir(), 0o755); err != nil {
				http.Error(w, "couldn't save the picture", 500)
				return
			}
			app.removeAlertImage()
			if err := os.WriteFile(filepath.Join(app.imagesDir(), alertImageName+ext), b, 0o644); err != nil {
				http.Error(w, "couldn't save the picture", 500)
				return
			}
		case "DELETE":
			app.removeAlertImage()
		default:
			http.Error(w, "method not allowed", 405)
			return
		}
		app.hub.Broadcast(chat.Event{Type: "settings"})
		w.WriteHeader(204)
	})

	mux.HandleFunc("GET /alert-image", func(w http.ResponseWriter, r *http.Request) {
		path, ext, _, ok := app.alertImage()
		if !ok {
			http.NotFound(w, r)
			return
		}
		f, err := os.Open(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		st, _ := f.Stat()
		w.Header().Set("Content-Type", imageTypes[ext])
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, alertImageName+ext, st.ModTime(), f)
	})
}
