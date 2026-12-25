package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type clipboardPaste struct{ Text, Image string }

var clipboardCommand = func(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).Output()
}

// removeOldImages drops pasted images of earlier sessions, which would
// otherwise stay in ~/.dscli/clipboard forever.
func removeOldImages(folder string, age time.Duration) {
	old, _ := filepath.Glob(filepath.Join(folder, "image-*"))
	for _, path := range old {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && time.Since(info.ModTime()) > age {
			_ = os.Remove(path)
		}
	}
}

func readClipboard() (clipboardPaste, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	wayland := os.Getenv("XDG_SESSION_TYPE") == "wayland"
	read := func(kind string) ([]byte, error) {
		if wayland {
			if kind == "TARGETS" {
				return clipboardCommand(ctx, "wl-paste", "--list-types")
			}
			return clipboardCommand(ctx, "wl-paste", "--no-newline", "--type", kind)
		}
		return clipboardCommand(ctx, "xclip", "-selection", "clipboard", "-o", "-t", kind)
	}
	targets, err := read("TARGETS")
	if err != nil {
		return clipboardPaste{}, fmt.Errorf("буфер обмена недоступен: установите xclip (X11) или wl-clipboard (Wayland)")
	}
	has := func(kind string) bool {
		for _, line := range strings.Split(string(targets), "\n") {
			if strings.TrimSpace(line) == kind {
				return true
			}
		}
		return false
	}
	for _, image := range []struct{ mime, ext string }{{"image/png", ".png"}, {"image/jpeg", ".jpg"}, {"image/webp", ".webp"}, {"image/gif", ".gif"}, {"image/bmp", ".bmp"}} {
		if !has(image.mime) {
			continue
		}
		data, err := read(image.mime)
		if err != nil {
			return clipboardPaste{}, err
		}
		if len(data) == 0 || len(data) > 50*1024*1024 {
			return clipboardPaste{}, fmt.Errorf("изображение пустое или больше 50 МБ")
		}
		if !strings.HasPrefix(http.DetectContentType(data), "image/") {
			return clipboardPaste{}, fmt.Errorf("в буфере нет корректного изображения")
		}
		home, _ := os.UserHomeDir()
		folder := filepath.Join(home, ".dscli", "clipboard")
		if err = os.MkdirAll(folder, 0700); err != nil {
			return clipboardPaste{}, err
		}
		removeOldImages(folder, 7*24*time.Hour)
		file, err := os.CreateTemp(folder, "image-*"+image.ext)
		if err != nil {
			return clipboardPaste{}, err
		}
		if _, err = file.Write(data); err != nil {
			file.Close()
			os.Remove(file.Name())
			return clipboardPaste{}, err
		}
		if err = file.Close(); err != nil {
			return clipboardPaste{}, err
		}
		return clipboardPaste{Image: file.Name()}, nil
	}
	for _, kind := range []string{"text/uri-list", "x-special/gnome-copied-files"} {
		if !has(kind) {
			continue
		}
		data, _ := read(kind)
		for _, line := range strings.Split(string(data), "\n") {
			uri, err := url.Parse(strings.TrimSpace(line))
			if err != nil || uri.Scheme != "file" || (uri.Host != "" && uri.Host != "localhost") {
				continue
			}
			path := uri.Path
			file, err := os.Open(path)
			if err != nil {
				continue
			}
			head := make([]byte, 512)
			n, _ := file.Read(head)
			info, err := file.Stat()
			file.Close()
			if err == nil && info.Mode().IsRegular() && info.Size() <= 50*1024*1024 && strings.HasPrefix(http.DetectContentType(head[:n]), "image/") {
				return clipboardPaste{Image: path}, nil
			}
		}
	}
	for _, kind := range []string{"UTF8_STRING", "text/plain;charset=utf-8", "text/plain", "STRING"} {
		if has(kind) {
			data, err := read(kind)
			return clipboardPaste{Text: string(data)}, err
		}
	}
	return clipboardPaste{}, fmt.Errorf("в буфере нет изображения или текста")
}
