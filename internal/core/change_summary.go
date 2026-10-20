package core

import "context"

// ListChangeSummaries avoids loading evidence and detection snapshots when only
// inventory metadata is needed. Returned values are not full finding records.
func ListChangeSummaries(ctx context.Context, reader ChangeReader) ([]BehavioralChange, error) {
	if fast, ok := reader.(interface {
		ListSummaries(context.Context) ([]BehavioralChange, error)
	}); ok {
		return fast.ListSummaries(ctx)
	}
	items, err := reader.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Evidence = nil
		items[i].DetectedBaseline = nil
		items[i].Notes = ""
		items[i].ReviewedBy = ""
	}
	return items, nil
}
