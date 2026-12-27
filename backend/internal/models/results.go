package models

import "time"

// PowerConsumptionNearTimestamp is one result of TagsManager.PowerConsumptionNearTimestamp
type PowerConsumptionNearTimestamp struct {
	Tag   *Tag      `json:"tag"`
	Value float64   `json:"value"`
	Time  time.Time `json:"time"`
}

// PaginatedResult is the { rows, meta } object returned by the paginated endpoints (/tagValueFloat and /logs).
// Rows holds a slice of row structs ([]TagValueFloat, []logRow).
type PaginatedResult struct {
	Rows any            `json:"rows"`
	Meta PaginationMeta `json:"meta"`
}

// PaginationMeta says which page the rows are and how many there are in all
type PaginationMeta struct {
	Total  int `json:"total"`
	Offset int `json:"offset"`
	Count  int `json:"count"`
	Pages  int `json:"pages"`
}

// NewPaginatedResult describes the page of count rows that starts at offset
func NewPaginatedResult(rows any, total int, offset int, count int) *PaginatedResult {
	return &PaginatedResult{
		Rows: rows,
		Meta: PaginationMeta{Total: total, Offset: offset, Count: count, Pages: max(0, (total-offset+count-1)/count)},
	}
}
