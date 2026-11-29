// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

// Progress is a cumulative snapshot for one output file. Preparation includes
// format detection and conversion; writing includes PDF image embedding.
// Finished is only reported after the archive writer has returned successfully.
type Progress struct {
	Phase    string `json:"phase"`
	Prepared int    `json:"prepared"`
	Written  int    `json:"written"`
	Total    int    `json:"total"`
}

type packTracker struct {
	Progress
	listeners []func(Progress)
}

func newPackTracker(chapters []*DownloadedChapter, listeners []func(Progress)) *packTracker {
	t := &packTracker{listeners: listeners}
	for _, ch := range chapters {
		t.Total += len(ch.Files)
	}
	t.Phase = "preparing"
	t.emit()
	return t
}

func (t *packTracker) emit() {
	for _, f := range t.listeners {
		if f != nil {
			f(t.Progress)
		}
	}
}
func (t *packTracker) prepared() { t.Prepared++; t.emit() }
func (t *packTracker) writing(progress func(int, int)) func(int, int) {
	t.Phase = "writing"
	t.emit()
	return func(page, bytes int) {
		progress(page, bytes)
		t.Written = min(t.Total, t.Written+page)
		t.emit()
	}
}
func (t *packTracker) finish(name string, err error) (string, error) {
	if err == nil {
		t.Phase = "finished"
		t.emit()
	}
	return name, err
}
