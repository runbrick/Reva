package service

import "github.com/runbrick/reva/internal/model"

// HistoryResults is the local history service's response storage. Listing
// history reads request summaries; the result is loaded only when opened.
type HistoryResults interface {
	HistoryService
	AddResult(entry model.HistoryEntry, collectionID string, response *model.Response) error
	Response(entryID string) (*model.Response, error)
	LatestResult(collectionID, requestID string) (response *model.Response, requestError string, err error)
	// ReplaceHistory updates the request summaries while retaining local
	// responses for entries that are still present.
	ReplaceHistory(entries []model.HistoryEntry) error
}
