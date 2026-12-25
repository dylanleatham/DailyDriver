package server

import "net/http"

// mountPhotos registers GET /photos/{key}. The photos work fills it in.
func mountPhotos(_ *http.ServeMux, _ Config) {}
