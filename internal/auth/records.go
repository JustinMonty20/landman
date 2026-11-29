package auth

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"

	"github.com/JustinMonty20/landman/internal/parcelrecords"
)

var recordIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func (s *server) recordsHandler(w http.ResponseWriter, r *http.Request) {
	if s.records == nil {
		http.Error(w, "Property records are unavailable. Configure the private reader and restart the API.", http.StatusServiceUnavailable)
		return
	}
	id := r.PathValue("id")
	if !recordIDPattern.MatchString(id) {
		http.Error(w, "Invalid parcel ID", http.StatusBadRequest)
		return
	}
	user, ok := s.detailUser(w, r)
	if !ok {
		return
	}
	settings := r.URL.Path == "/api/me/favorites/"+id+"/records/settings"
	ack := r.URL.Path == "/api/me/favorites/"+id+"/records/changes/review"
	if r.Method != http.MethodGet {
		if r.Header.Get("Origin") != s.origin {
			http.Error(w, "Invalid request origin", http.StatusForbidden)
			return
		}
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "Expected JSON", http.StatusUnsupportedMediaType)
			return
		}
	}
	if !settings && !ack && r.Method == http.MethodGet {
		var before, changeBefore int64
		for key, values := range r.URL.Query() {
			if (key != "before" && key != "changes_before") || len(values) != 1 {
				http.Error(w, "Invalid cursor", 400)
				return
			}
			value, e := strconv.ParseInt(values[0], 10, 64)
			if e != nil || value < 1 {
				http.Error(w, "Invalid cursor", 400)
				return
			}
			if key == "before" {
				before = value
			} else {
				changeBefore = value
			}
		}
		result, e := s.records.Read(r.Context(), user.ID, id, before, changeBefore)
		s.sendRecord(w, result, e, 200)
		return
	}
	if ack && r.Method == http.MethodPost {
		var input struct {
			Through  int64 `json:"through"`
			Revision int64 `json:"revision"`
		}
		if !recordBody(w, r, &input) {
			return
		}
		result, e := s.records.Acknowledge(r.Context(), user.ID, id, input.Through, input.Revision)
		s.sendRecord(w, map[string]int64{"reviewed_change_id": result, "revision": input.Revision + 1}, e, 200)
		return
	}
	if !settings && !ack && r.Method == http.MethodPost {
		var body struct{}
		if !recordBody(w, r, &body) {
			return
		}
		result, e := s.records.Request(r.Context(), user.ID, id)
		s.sendRecord(w, result, e, http.StatusAccepted)
		return
	}
	if settings && r.Method == http.MethodPut {
		var input struct {
			Enabled          bool  `json:"enabled"`
			IntervalMinutes  *int  `json:"interval_minutes"`
			Revision         int64 `json:"revision"`
			ResumeSpatialest bool  `json:"resume_spatialest"`
			ResumeDevnet     bool  `json:"resume_devnet"`
		}
		if !recordBody(w, r, &input) {
			return
		}
		result, e := s.records.SetSettings(r.Context(), user.ID, id, parcelrecords.Settings{Enabled: input.Enabled, IntervalMinutes: input.IntervalMinutes, Revision: input.Revision, SpatialestPaused: input.ResumeSpatialest, DevnetPaused: input.ResumeDevnet})
		s.sendRecord(w, result, e, 200)
		return
	}
	http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
}
func recordBody(w http.ResponseWriter, r *http.Request, out any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 512)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(out); e != nil {
		http.Error(w, "Invalid JSON", 400)
		return false
	}
	var rest any
	if e := d.Decode(&rest); !errors.Is(e, io.EOF) {
		http.Error(w, "Invalid JSON", 400)
		return false
	}
	return true
}
func (s *server) sendRecord(w http.ResponseWriter, value any, e error, success int) {
	if errors.Is(e, parcelrecords.ErrNotFavorite) {
		http.Error(w, "Active Union County favorite not found", http.StatusNotFound)
		return
	}
	if errors.Is(e, parcelrecords.ErrConflict) {
		http.Error(w, "Settings changed in another tab", http.StatusConflict)
		return
	}
	if errors.Is(e, parcelrecords.ErrInvalidSettings) {
		http.Error(w, "Choose an interval between 1 and 90 days", http.StatusBadRequest)
		return
	}
	if e != nil {
		http.Error(w, "Private property records unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(success)
	_ = json.NewEncoder(w).Encode(value)
}

func (s *server) recordChecksHandler(w http.ResponseWriter, r *http.Request) {
	if s.records == nil {
		http.Error(w, "Private property records unavailable", http.StatusServiceUnavailable)
		return
	}
	user, ok := s.detailUser(w, r)
	if !ok {
		return
	}
	cursor := ""
	if len(r.URL.Query()) > 0 {
		if len(r.URL.Query()) != 1 || len(r.URL.Query()["after"]) != 1 {
			http.Error(w, "Invalid cursor", 400)
			return
		}
		cursor = r.URL.Query().Get("after")
		if !recordIDPattern.MatchString(cursor) {
			http.Error(w, "Invalid cursor", 400)
			return
		}
	}
	result, e := s.records.ListChecks(r.Context(), user.ID, cursor)
	s.sendRecord(w, result, e, 200)
}
