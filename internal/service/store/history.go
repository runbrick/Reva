package store

import (
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
)

type historyService struct{ s *Store }

// historyRecord keeps response references in the index and response data in
// individual files, so sending and listing requests never read older bodies.
type historyRecord struct {
	Version      int    `json:"version"`
	CollectionID string `json:"collectionId,omitempty"`
	ResponseID   string `json:"responseId,omitempty"`
	model.HistoryEntry
}

func (v historyService) Revision() uint64 {
	v.s.mu.RLock()
	defer v.s.mu.RUnlock()
	return v.s.historyRevision
}

func (h historyService) List() []model.HistoryEntry {
	h.s.mu.RLock()
	defer h.s.mu.RUnlock()
	if len(h.s.history) == 0 {
		return nil
	}
	entries := make([]model.HistoryEntry, len(h.s.history))
	for i, record := range h.s.history {
		entries[i] = record.HistoryEntry
		entries[i].Request = record.Request.Clone()
	}
	return entries
}

func (h historyService) Add(entry model.HistoryEntry) error {
	return h.AddResult(entry, "", nil)
}

func (h historyService) AddResult(entry model.HistoryEntry, collectionID string, response *model.Response) error {
	h.s.mu.Lock()
	defer h.s.mu.Unlock()
	record := newHistoryRecord(entry)
	record.CollectionID = collectionID
	if response != nil {
		record.ResponseID = storage.NewID()
		snapshot := *response
		// The effective URL can contain expanded credentials. The request
		// snapshot already records its authored URL.
		snapshot.URL = ""
		if err := storage.WriteJSON(h.s.historyResponsePath(record.ResponseID), &snapshot); err != nil {
			return err
		}
	}
	entries := make([]historyRecord, min(len(h.s.history)+1, h.s.settings.HistoryLimit))
	entries[0] = record
	copy(entries[1:], h.s.history)
	if err := h.s.saveHistory(entries); err != nil {
		if record.ResponseID != "" {
			_ = os.Remove(h.s.historyResponsePath(record.ResponseID))
		}
		return err
	}
	return nil
}

func newHistoryRecord(entry model.HistoryEntry) historyRecord {
	if entry.ID == "" {
		entry.ID = storage.NewID()
	}
	if entry.At.IsZero() {
		entry.At = time.Now().UTC()
	}
	entry.Request = entry.Request.Clone()
	return historyRecord{Version: model.SchemaVersion, HistoryEntry: entry}
}

func (h historyService) Response(entryID string) (*model.Response, error) {
	h.s.mu.RLock()
	defer h.s.mu.RUnlock()
	for _, record := range h.s.history {
		if record.ID == entryID {
			return h.s.readHistoryResponse(record.ResponseID)
		}
	}
	return nil, nil
}

func (h historyService) LatestResult(collectionID, requestID string) (*model.Response, string, error) {
	h.s.mu.RLock()
	defer h.s.mu.RUnlock()
	var draft *historyRecord
	for i := range h.s.history {
		record := &h.s.history[i]
		if record.Request.ID != requestID {
			continue
		}
		if record.CollectionID == collectionID {
			response, err := h.s.readHistoryResponse(record.ResponseID)
			return response, record.Error, err
		}
		if draft == nil && record.CollectionID == "" && record.ResponseID != "" {
			draft = record
		}
	}
	// Saving a draft into a collection keeps its request ID.
	if draft != nil {
		response, err := h.s.readHistoryResponse(draft.ResponseID)
		return response, draft.Error, err
	}
	return nil, "", nil
}

func (s *Store) readHistoryResponse(id string) (*model.Response, error) {
	if id == "" {
		return nil, nil
	}
	if !validResponseID(id) {
		return nil, errors.New("invalid history response ID")
	}
	var response model.Response
	if err := storage.ReadJSON(s.historyResponsePath(id), &response); err != nil {
		return nil, err
	}
	return &response, nil
}

func validResponseID(id string) bool {
	var decoded [8]byte
	if len(id) != hex.EncodedLen(len(decoded)) {
		return false
	}
	_, err := hex.Decode(decoded[:], []byte(id))
	return err == nil
}

func (s *Store) historyResponsePath(id string) string {
	return filepath.Join(s.dir, storage.HistoryResponsesDir, id+".json")
}

func (h historyService) ReplaceHistory(entries []model.HistoryEntry) error {
	h.s.mu.Lock()
	defer h.s.mu.Unlock()
	previous := make(map[string]*historyRecord, len(h.s.history))
	for i := range h.s.history {
		record := &h.s.history[i]
		previous[record.ID] = record
	}
	entries = entries[:min(len(entries), h.s.settings.HistoryLimit)]
	records := make([]historyRecord, len(entries))
	for i, entry := range entries {
		record := newHistoryRecord(entry)
		if old, ok := previous[entry.ID]; ok && old.At.Equal(entry.At) && old.Request.ID == entry.Request.ID {
			record.CollectionID, record.ResponseID = old.CollectionID, old.ResponseID
		}
		records[i] = record
	}
	return h.s.saveHistory(records)
}

func (h historyService) Delete(id string) error {
	h.s.mu.Lock()
	defer h.s.mu.Unlock()
	entries := slices.DeleteFunc(slices.Clone(h.s.history), func(e historyRecord) bool { return e.ID == id })
	return h.s.saveHistory(entries)
}

func (h historyService) Clear() error {
	h.s.mu.Lock()
	defer h.s.mu.Unlock()
	return h.s.saveHistory(nil)
}

func trim(entries []historyRecord, limit int) []historyRecord {
	if len(entries) > limit {
		return slices.Clone(entries[:limit])
	}
	return entries
}

func (s *Store) saveHistory(entries []historyRecord) error {
	if entries == nil {
		entries = []historyRecord{}
	}
	if err := storage.WriteJSON(filepath.Join(s.dir, "history.json"), entries); err != nil {
		return err
	}
	previous := s.history
	s.history = entries
	s.historyRevision = nextRevision.Add(1)
	retained := make(map[string]bool, len(entries))
	for _, record := range entries {
		retained[record.ResponseID] = true
	}
	for _, record := range previous {
		if !retained[record.ResponseID] && validResponseID(record.ResponseID) {
			_ = os.Remove(s.historyResponsePath(record.ResponseID))
		}
	}
	return nil
}
