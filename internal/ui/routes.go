package ui

import "net/http"

func (h *Handler) LoginPage(w http.ResponseWriter, r *http.Request) {
	h.renderer.RenderStandalone(w, "login", nil)
}
