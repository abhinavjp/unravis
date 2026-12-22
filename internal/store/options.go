package store

import "api-audit-explorer/internal/mongoversion"

// Option configures a Store at construction.
type Option func(*Store)

// WithBroadScans permits census (broad) scans against live sources. The default
// is false.
func WithBroadScans(allowed bool) Option {
	return func(s *Store) { s.allowBroadScans = allowed }
}

// WithDocsExaminedBudget caps docsExamined per query. Zero leaves it unset.
func WithDocsExaminedBudget(n int64) Option {
	return func(s *Store) { s.docsExaminedBudget = n }
}

// WithMongoVersionBook remembers the MongoDB generation and driver path of every server a source is opened on, so a later change is
// noticed and a driver path change waits for the person (BL-1027, BL-1028). nil remembers nothing.
func WithMongoVersionBook(book *mongoversion.Book) Option {
	return func(s *Store) { s.versions = book }
}

// WithMongoDriverHold keeps a source closed when its server's MongoDB changed so that it needs another driver path, until the person
// accepts the change (BL-1028: never a silent switch). The app turns it on with its version memory (the offer screen was approved
// with the hold on, BL-AUD-061, 22 Dec 2026); a store without it opens the source and the change only waits in the memory.
func WithMongoDriverHold() Option {
	return func(s *Store) { s.holdDriverChange = true }
}
