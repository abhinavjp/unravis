package importer

// HostFiler files the machine names read inside one file under host labels,
// by the rule Options.LookupHost and Options.UnlistedFallback describe: a name
// the host list knows takes its listed hint; a name it does not know is filed
// under the host the person picked, but only where the fallback is allowed
// (the explicit import, or no host map wired) and for one machine only. A
// second distinct unlisted name, or an unlisted name in a file whose other
// names are listed under the picked host's own label, refuses the file, so
// several machines are never merged under one label. Names are compared by
// HostKey. It is the rule the IIS and log4net XML importers apply inline.
//
// A HostFiler belongs to one Parse call; it is not safe for concurrent use.
type HostFiler struct {
	opts           Options
	machines       map[string]struct{} // unlisted names (HostKey) filed under the picked host
	listedAsPicked bool                // a listed name resolved to the picked host's label
}

// NewHostFiler returns a HostFiler for one file.
func NewHostFiler(opts Options) *HostFiler {
	return &HostFiler{opts: opts, machines: map[string]struct{}{}}
}

// File returns the host a non-empty machine name is filed under, or
// ErrUnknownHost when the file is to be refused. The caller records the raw
// name with Report.Observe and may cache the answer per raw name.
func (f *HostFiler) File(name string) (HostHint, error) {
	picked := f.opts.Host != nil && f.opts.Host.Label != ""
	if h, ok := f.opts.LookupHost(name); ok {
		if picked && h.Label == f.opts.Host.Label {
			f.listedAsPicked = true
			if len(f.machines) > 0 { // an unlisted machine already carries this label
				return HostHint{}, ErrUnknownHost
			}
		}
		return h, nil
	}
	if !picked || !f.opts.UnlistedFallback() {
		return HostHint{}, ErrUnknownHost
	}
	key := HostKey(name)
	if _, seen := f.machines[key]; !seen {
		if len(f.machines) > 0 || f.listedAsPicked { // a second machine would share one label
			return HostHint{}, ErrUnknownHost
		}
		f.machines[key] = struct{}{}
	}
	return *f.opts.Host, nil
}
