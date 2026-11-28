package parcelcrm

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/JustinMonty20/landman/internal/bravesearch"
	"github.com/jackc/pgx/v5"
)

type researchRequest struct {
	Query             string `json:"query"`
	SourceFingerprint string `json:"source_fingerprint"`
}

// ServeResearch receives a resolved account. Search results stay in this response, not the CRM database.
func (c *Contacts) ServeResearch(w http.ResponseWriter, r *http.Request, user AccountID, origin string) {
	w.Header().Set("Cache-Control", "no-store")
	parcel := strings.TrimPrefix(r.URL.Path, "/api/me/favorites/")
	parcel = strings.TrimSuffix(parcel, "/research")
	if !uuid(parcel) || r.URL.Path != "/api/me/favorites/"+parcel+"/research" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.Method == http.MethodPost {
		if r.Header.Get("Origin") != origin {
			http.Error(w, "Invalid request origin", http.StatusForbidden)
			return
		}
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "Expected JSON", http.StatusUnsupportedMediaType)
			return
		}
	}
	var req researchRequest
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 512)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&req) != nil {
			failure(w, errInvalid)
			return
		}
		var extra any
		if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) || !bravesearch.ValidQuery(req.Query) || len(req.SourceFingerprint) != 64 {
			failure(w, errInvalid)
			return
		}
	}
	source, favorite, excluded, err := c.source(r.Context(), c.DB, user, parcel, false)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !favorite) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		failure(w, err)
		return
	}
	enabled := !excluded && c.Brave != nil
	if r.Method == http.MethodGet {
		reason := ""
		if !enabled {
			reason = "Research is unavailable for this saved lead"
		}
		send(w, struct {
			Enabled bool   `json:"enabled"`
			Reason  string `json:"reason"`
		}{enabled, reason})
		return
	}
	if !enabled {
		http.Error(w, "Research is unavailable for this saved lead", http.StatusConflict)
		return
	}
	if req.SourceFingerprint != source.Fingerprint {
		http.Error(w, "Owner or mailing source changed. Reload and retry.", http.StatusConflict)
		return
	}
	log.Printf("business research stage=requested source=brave parcel=%s count=0", parcel)
	response, err := c.Brave.Search(r.Context(), req.Query)
	if err != nil {
		log.Printf("business research stage=failed source=brave parcel=%s count=0", parcel)
		if errors.Is(err, bravesearch.ErrBusy) {
			http.Error(w, "Research is busy. Try again later.", http.StatusTooManyRequests)
			return
		}
		var status *bravesearch.StatusError
		if errors.As(err, &status) && status.StatusCode == http.StatusTooManyRequests {
			http.Error(w, "Research is busy. Try again later.", http.StatusTooManyRequests)
			return
		}
		http.Error(w, "Research unavailable. Try again later.", http.StatusServiceUnavailable)
		return
	}
	log.Printf("business research stage=finished source=brave parcel=%s count=%d", parcel, len(response.Results))
	send(w, struct {
		Results              []bravesearch.Result `json:"results"`
		MoreResultsAvailable bool                 `json:"more_results_available"`
		Provider             string               `json:"provider"`
	}{response.Results, response.MoreResultsAvailable, "brave"})
}
