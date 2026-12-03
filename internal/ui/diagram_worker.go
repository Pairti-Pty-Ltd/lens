package ui

import (
	"context"
	"image"
	"sync/atomic"
	"time"

	"pairti-lense/internal/diagram"
)

// DiagramWorker renders native preview images without blocking the window.
// The window owns the queue producers and page caches. A closed ready channel
// publishes an immutable result that can also be consumed by a sibling pane.
type DiagramWorker struct {
	jobs    chan *diagramJob
	cancel  context.CancelFunc
	stopped chan struct{}
	changed atomic.Bool
}

type diagramJob struct {
	lang, source string
	ready        chan struct{}
	img          image.Image
	err          error
}

func NewDiagramWorker(wake func()) *DiagramWorker {
	ctx, cancel := context.WithCancel(context.Background())
	w := &DiagramWorker{jobs: make(chan *diagramJob, 8), cancel: cancel, stopped: make(chan struct{})}
	go func() {
		defer close(w.stopped)
		for ctx.Err() == nil {
			select {
			case <-ctx.Done():
				return
			case job := <-w.jobs:
				task, stop := context.WithTimeout(ctx, 20*time.Second)
				job.img, job.err = diagram.Render(task, job.lang, job.source)
				stop()
				close(job.ready)
				w.changed.Store(true)
				wake()
			}
		}
	}()
	return w
}

func (w *DiagramWorker) Close() {
	w.cancel()
	<-w.stopped
}

func (w *DiagramWorker) Changed() bool { return w.changed.Swap(false) }

func (w *DiagramWorker) submit(lang, source string) *diagramJob {
	job := &diagramJob{lang: lang, source: source, ready: make(chan struct{})}
	select {
	case w.jobs <- job:
		return job
	default:
		return nil // The next completion wakes the window to retry.
	}
}

func (p *Page) SetDiagramWorker(w *DiagramWorker) { p.diagramWorker = w }

func (p *Page) RefreshPendingDiagrams() {
	if p.waitingDiagrams {
		if p.anchor.Line == 0 {
			p.anchor = p.Passage()
		}
		p.MarkNeedsLayout()
		p.SetNeedsRedraw(true)
	}
}
