package evidence

// KnownSource reports whether name is an importer the case export knows. A reader that must not print free text from a case file prints
// "other" for any source that is not on this list.
func KnownSource(name string) bool { _, ok := exportKinds[name]; return ok }

// KnownKind reports whether kind is on the fixed list of the given source (the same list the case export uses).
func KnownKind(source, kind string) bool { return exportKinds[source][kind] }

// knownUnits is the fixed set of event units (see Event.Unit).
var knownUnits = set("ms", "percent-host", "percent-one-core", "count", "bytes", "percent", "per-sec", "ratio")

// KnownUnit reports whether unit is one of the fixed units of an event.
func KnownUnit(unit string) bool { return knownUnits[unit] }
