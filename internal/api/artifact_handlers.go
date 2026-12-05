package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	runID := r.PathValue("runId")
	raw, err := s.store.ReadRun(runID)
	if err != nil {
		if os.IsNotExist(err) {
			writeAPIError(w, http.StatusNotFound, "run_not_found", "未落盘或不存在的字体回退运行记录: "+runID)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "run_read_failed", err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Run-Id", runID)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleFontFile(w http.ResponseWriter, r *http.Request) {
	fontID := r.PathValue("fontId")
	font, ok := s.bundle.Manifest.Font(fontID)
	if !ok {
		writeAPIError(w, http.StatusNotFound, "font_not_found", "清单中没有字体 "+fontID)
		return
	}
	path := s.bundle.Manifest.FontPath(font)
	if !safeFontPath(path, s.bundle.Dir) {
		writeAPIError(w, http.StatusForbidden, "font_path_forbidden", "字体路径不在数据目录内")
		return
	}
	if _, err := os.Stat(path); err != nil {
		writeAPIError(w, http.StatusNotFound, "font_file_missing", "字体文件不存在: "+font.Name+"（"+path+"）")
		return
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".otf":
		w.Header().Set("Content-Type", "font/otf")
	case ".ttf":
		w.Header().Set("Content-Type", "font/ttf")
	case ".ttc":
		w.Header().Set("Content-Type", "font/collection")
	default:
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	http.ServeFile(w, r, path)
}

func safeFontPath(path, dataDir string) bool {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	absData, err := filepath.Abs(dataDir)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absData, absPath)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
