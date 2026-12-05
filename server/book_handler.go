package server

import (
	"net/http"

	"readingreturn/rrm"
)

type bookRequest struct {
	Title string `json:"title"`
}

func (s *Server) upsertBook(w http.ResponseWriter, r *http.Request) {
	bookID := r.PathValue("bookID")
	var req bookRequest
	if !decode(w, r, &req) {
		return
	}
	book, err := s.Manager.UpsertBook(bookID, req.Title)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, book)
}

func (s *Server) getBook(w http.ResponseWriter, r *http.Request) {
	book := s.Manager.Book()
	if book == nil || book.ID != r.PathValue("bookID") {
		writeError(w, rrm.ErrNotFound)
		return
	}
	writeJSON(w, http.StatusOK, book)
}

func (s *Server) putChapter(w http.ResponseWriter, r *http.Request) {
	bookID := r.PathValue("bookID")
	chapterID := r.PathValue("chapterID")
	var ch rrm.Chapter
	if !decode(w, r, &ch) {
		return
	}
	ch.ID = chapterID

	existing, err := s.Manager.Chapter(chapterID)
	if err == nil {
		updated, affected, err := s.Manager.UpdateChapterContent(ch)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"book":       bookID,
			"chapter":    updated,
			"oldVersion": existing.Version,
			"remapped":   affected,
		})
		return
	}

	chapter, err := s.Manager.PutChapter(ch)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"chapter": chapter})
}

func (s *Server) deleteChapter(w http.ResponseWriter, r *http.Request) {
	chapterID := r.PathValue("chapterID")
	affected, err := s.Manager.DeleteChapter(chapterID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"deletedChapter": chapterID,
		"fallbackPoints": affected,
	})
}
