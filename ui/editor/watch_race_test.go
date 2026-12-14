package editor

import (
	"sync"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestInvalidateWhileEditorsDetach has a highlighter's background work
// draw the editors again, and another goroutine edit their buffer,
// while the window closing detaches them: under -race, the editors'
// watchers must not read what detaching writes (#3756).
func TestInvalidateWhileEditorsDetach(t *testing.T) {
	buf := NewBuffer("one\ntwo\n")
	start, done := make(chan struct{}), make(chan struct{})
	var wg sync.WaitGroup
	buf.SetLanguage(&Language{
		Name: "InvalidateRace",
		Tokenizer: HighlighterFunc(func(s Snapshot, invalidate func()) Highlighter {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				for {
					select {
					case <-done:
						return
					default:
						invalidate()
					}
				}
			}()
			return &snapshotHighlighter{text: s}
		}),
	})
	states := make([]*State, 8)
	for i := range states {
		states[i] = &State{Buffer: buf}
	}
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			for _, st := range states {
				View(st).Style(style.Width(style.Fill), style.Height(10))
			}
		})
	}, 400, 300)
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		for i := 0; ; i++ {
			select {
			case <-done:
				return
			default:
				buf.Set([]string{"one\ntwo\n", "three\n"}[i%2])
			}
		}
	}()
	close(start)
	tt.Close()
	close(done)
	wg.Wait()
}
