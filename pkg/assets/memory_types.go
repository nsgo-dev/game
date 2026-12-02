package assets

// MemoryTracker receives decoded asset memory accounting and budget checks from
// a Manager. *gamedebug.MemoryTracker implements MemoryTracker directly.
type MemoryTracker interface {
	TrackAsset(group, name, kind string, bytes int64)
	ReleaseGroup(group string)
	CheckBudget(group string) error
	CheckAllBudgets() error
	TotalBudget() int64
	TotalBytes() int64
}
