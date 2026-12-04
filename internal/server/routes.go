package server

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/panel", s.handlePanel)
	s.mux.HandleFunc("GET /api/records", s.handleRecords)
	s.mux.HandleFunc("POST /api/batch", s.handleBatch)
}
