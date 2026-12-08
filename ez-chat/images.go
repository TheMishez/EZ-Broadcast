package main

// Pictures for the alert box, kept in an "images" folder next to ez-chat.json:
//   - alert-background.<ext>: one picture behind every alert card;
//   - alert-<event>.<ext>: the image, GIF or video shown on an alert of that
//     type ("all" is used for any type without its own).

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

const (
	maxImageBytes = 10 << 20
	maxMediaBytes = 25 << 20
)

var imageTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp"}
var videoTypes = map[string]string{".webm": "video/webm", ".mp4": "video/mp4"}

// The alert types that can have their own image; "all" is the fallback.
var mediaEvents = append([]string{"all"}, alertEvents...)

// mediaExt recognises PNG, JPEG, GIF, WebP, WebM and MP4 by their first bytes;
// "" if it's none of them.
func mediaExt(b []byte) string {
	switch {
	case len(b) >= 8 && bytes.Equal(b[:8], []byte("\x89PNG\r\n\x1a\n")):
		return ".png"
	case len(b) >= 3 && bytes.Equal(b[:3], []byte{0xFF, 0xD8, 0xFF}):
		return ".jpg"
	case len(b) >= 6 && (bytes.Equal(b[:6], []byte("GIF87a")) || bytes.Equal(b[:6], []byte("GIF89a"))):
		return ".gif"
	case len(b) >= 12 && bytes.Equal(b[:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")):
		return ".webp"
	case len(b) >= 4 && bytes.Equal(b[:4], []byte{0x1A, 0x45, 0xDF, 0xA3}):
		return ".webm"
	case len(b) >= 12 && bytes.Equal(b[4:8], []byte("ftyp")):
		return ".mp4"
	}
	return ""
}

func mediaType(ext string) string {
	if t, ok := imageTypes[ext]; ok {
		return t
	}
	return videoTypes[ext]
}

func (a *App) imagesDir() string { return filepath.Join(filepath.Dir(a.cfgPath), "images") }

const alertImageName = "alert-background"

// imageFile finds an uploaded file by name (without extension).
func (a *App) imageFile(name string) (path, ext string, mod int64, ok bool) {
	for _, types := range []map[string]string{imageTypes, videoTypes} {
		for e := range types {
			p := filepath.Join(a.imagesDir(), name+e)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, e, st.ModTime().UnixMilli(), true
			}
		}
	}
	return "", "", 0, false
}

func (a *App) alertImage() (path, ext string, mod int64, ok bool) { return a.imageFile(alertImageName) }

func (a *App) removeImage(name string) {
	for _, types := range []map[string]string{imageTypes, videoTypes} {
		for e := range types {
			_ = os.Remove(filepath.Join(a.imagesDir(), name+e))
		}
	}
}

// MediaFile tells the alert box about an uploaded alert image.
type MediaFile struct {
	Mod   int64 `json:"mod"`             // modification time, to reload after a change
	Video bool  `json:"video,omitempty"` // WebM/MP4 rather than a picture
}

func (a *App) mediaFiles() map[string]MediaFile {
	var out map[string]MediaFile
	for _, ev := range mediaEvents {
		if _, ext, mod, ok := a.imageFile("alert-" + ev); ok {
			if out == nil {
				out = map[string]MediaFile{}
			}
			_, video := videoTypes[ext]
			out[ev] = MediaFile{Mod: mod, Video: video}
		}
	}
	return out
}

// uploadHandler saves (POST, the file as the body) or removes (DELETE) the
// file called name, then tells open alert boxes to reload.
func uploadHandler(app *App, w http.ResponseWriter, r *http.Request, name string, limit int64, videoOK bool) {
	switch r.Method {
	case "POST":
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
		if err != nil {
			http.Error(w, fmt.Sprintf("That file is too big (up to %d MB)", limit>>20), 413)
			return
		}
		ext := mediaExt(b)
		_, video := videoTypes[ext]
		if ext == "" || (video && !videoOK) {
			if videoOK {
				http.Error(w, "Please use a PNG, JPG, GIF, WebP, WebM or MP4 file", 415)
			} else {
				http.Error(w, "Please use a PNG, JPG, GIF or WebP picture", 415)
			}
			return
		}
		if err := os.MkdirAll(app.imagesDir(), 0o755); err != nil {
			http.Error(w, "couldn't save the file", 500)
			return
		}
		app.removeImage(name)
		if err := os.WriteFile(filepath.Join(app.imagesDir(), name+ext), b, 0o644); err != nil {
			http.Error(w, "couldn't save the file", 500)
			return
		}
	case "DELETE":
		app.removeImage(name)
	default:
		http.Error(w, "method not allowed", 405)
		return
	}
	app.hub.Broadcast(chat.Event{Type: "settings"})
	w.WriteHeader(204)
}

func serveImage(app *App, w http.ResponseWriter, r *http.Request, name string) {
	path, ext, _, ok := app.imageFile(name)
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
	w.Header().Set("Content-Type", mediaType(ext))
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, name+ext, st.ModTime(), f)
}

// packDir is where the installer puts the EZ overlay pack's alert animations:
// <app>\overlays\alerts, next to the ez-chat folder.
func (a *App) packDir() string {
	return filepath.Join(cmp.Or(a.exeDir, filepath.Dir(a.cfgPath)), "..", "overlays", "alerts")
}

// packFiles lists the overlay pack's alert files by alert type.
func (a *App) packFiles() map[string]string {
	out := map[string]string{}
	for _, ev := range alertEvents {
		p := filepath.Join(a.packDir(), "alert-"+ev+".webm")
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			out[ev] = p
		}
	}
	return out
}

// usePack copies the overlay pack's animation for each alert type over that
// type's own image. The "every alert" image is left alone.
func (a *App) usePack() error {
	files := a.packFiles()
	if len(files) == 0 {
		return os.ErrNotExist
	}
	if err := os.MkdirAll(a.imagesDir(), 0o755); err != nil {
		return err
	}
	for ev, src := range files {
		b, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		a.removeImage("alert-" + ev)
		if err := os.WriteFile(filepath.Join(a.imagesDir(), "alert-"+ev+filepath.Ext(src)), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func addImageRoutes(mux *http.ServeMux, app *App) {
	// "Use the EZ overlay pack" in settings.
	mux.HandleFunc("/api/alert-pack", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method not allowed", 405)
			return
		}
		if err := app.usePack(); errors.Is(err, os.ErrNotExist) {
			http.Error(w, "The EZ overlay pack isn't installed. Run the EZGG Live installer and tick it.", 404)
			return
		} else if err != nil {
			http.Error(w, "couldn't copy the overlay pack", 500)
			return
		}
		app.hub.Broadcast(chat.Event{Type: "settings"})
		w.WriteHeader(204)
	})

	// The background picture behind every alert card.
	mux.HandleFunc("/api/alert-image", func(w http.ResponseWriter, r *http.Request) {
		uploadHandler(app, w, r, alertImageName, maxImageBytes, false)
	})
	mux.HandleFunc("GET /alert-image", func(w http.ResponseWriter, r *http.Request) {
		serveImage(app, w, r, alertImageName)
	})

	// The image, GIF or video shown on each type of alert.
	mux.HandleFunc("/api/alert-media/{event}", func(w http.ResponseWriter, r *http.Request) {
		ev := r.PathValue("event")
		if !slices.Contains(mediaEvents, ev) {
			http.NotFound(w, r)
			return
		}
		uploadHandler(app, w, r, "alert-"+ev, maxMediaBytes, true)
	})
	mux.HandleFunc("GET /alert-media/{event}", func(w http.ResponseWriter, r *http.Request) {
		ev := r.PathValue("event")
		if !slices.Contains(mediaEvents, ev) {
			http.NotFound(w, r)
			return
		}
		serveImage(app, w, r, "alert-"+ev)
	})
}
