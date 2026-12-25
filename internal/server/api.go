package server

import "net/http"

// mountAPI registers the /api/ routes. The catalog work fills it in.
func mountAPI(_ *http.ServeMux, _ Config) {}
