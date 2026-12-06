package main

// Custom alert sounds: one uploaded file per alert type, kept in a "sounds"
// folder next to ez-chat.json and served back to the alert box.

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
)

const maxSoundBytes = 5 << 20

var soundTypes = map[string]string{".mp3": "audio/mpeg", ".wav": "audio/wav", ".ogg": "audio/ogg"}

// soundExt recognises MP3, WAV and OGG files by their first bytes; "" if it's none of them.
func soundExt(b []byte) string {
	switch {
	case len(b) >= 12 && bytes.Equal(b[:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WAVE")):
		return ".wav"
	case len(b) >= 4 && bytes.Equal(b[:4], []byte("OggS")):
		return ".ogg"
	case len(b) >= 3 && bytes.Equal(b[:3], []byte("ID3")),
		len(b) >= 2 && b[0] == 0xFF && b[1]&0xE0 == 0xE0: // MPEG audio frame
		return ".mp3"
	}
	return ""
}

func (a *App) soundsDir() string { return filepath.Join(filepath.Dir(a.cfgPath), "sounds") }

// soundFile finds the uploaded file for an alert type.
func (a *App) soundFile(event string) (path, ext string, mod int64, ok bool) {
	for e := range soundTypes {
		p := filepath.Join(a.soundsDir(), event+e)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, e, st.ModTime().UnixMilli(), true
		}
	}
	return "", "", 0, false
}

func (a *App) removeSound(event string) {
	for e := range soundTypes {
		_ = os.Remove(filepath.Join(a.soundsDir(), event+e))
	}
}

func validAlertEvent(e string) bool { return slices.Contains(alertEvents, e) }

func addSoundRoutes(mux *http.ServeMux, app *App) {
	// Upload (POST, the file as the body) or remove (DELETE) an alert type's sound.
	mux.HandleFunc("/api/sounds/{event}", func(w http.ResponseWriter, r *http.Request) {
		ev := r.PathValue("event")
		if !validAlertEvent(ev) {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case "POST":
			b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSoundBytes))
			if err != nil {
				http.Error(w, "Sound files can be up to 5 MB", 413)
				return
			}
			ext := soundExt(b)
			if ext == "" {
				http.Error(w, "Please use an MP3, WAV or OGG file", 415)
				return
			}
			if err := os.MkdirAll(app.soundsDir(), 0o755); err != nil {
				http.Error(w, "couldn't save the sound", 500)
				return
			}
			app.removeSound(ev)
			if err := os.WriteFile(filepath.Join(app.soundsDir(), ev+ext), b, 0o644); err != nil {
				http.Error(w, "couldn't save the sound", 500)
				return
			}
		case "DELETE":
			app.removeSound(ev)
		default:
			http.Error(w, "method not allowed", 405)
			return
		}
		w.WriteHeader(204)
	})

	// The alert box plays these.
	mux.HandleFunc("GET /sounds/{event}", func(w http.ResponseWriter, r *http.Request) {
		ev := r.PathValue("event")
		path, ext, _, ok := app.soundFile(ev)
		if !validAlertEvent(ev) || !ok {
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
		w.Header().Set("Content-Type", soundTypes[ext])
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, ev+ext, st.ModTime(), f)
	})
}

// alertStyleReply is the style plus which sound files exist.
func (a *App) alertStyleReply() AlertStyle {
	st := a.config().Alerts.withDefaults()
	for _, ev := range alertEvents {
		if _, _, mod, ok := a.soundFile(ev); ok {
			if st.SoundFiles == nil {
				st.SoundFiles = map[string]int64{}
			}
			st.SoundFiles[ev] = mod
		}
	}
	if _, _, mod, ok := a.alertImage(); ok {
		st.BackgroundFile = mod
	}
	st.MediaFiles = a.mediaFiles()
	st.Pack = len(a.packFiles()) > 0
	return st
}
