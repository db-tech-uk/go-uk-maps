package labelblocks

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/db-tech-uk/go-logger/logger"
)

// Prewarm decides and stores every block of an area (National Grid metres)
// at each zoom, so tiles there need not wait for them; if include is set,
// only the blocks it includes (given their area in metres). Blocks are
// decided a colour at a time, workers at once: blocks of one colour are never
// neighbours, and those of lower colours they depend on are done by then.
func (s *Service) Prewarm(zooms []float64, minE, minN, maxE, maxN float64, workers int, include func(minE, minN, maxE, maxN float64) bool) error {
	if workers < 1 {
		workers = 1
	}

	for _, zoom := range zooms {
		mpp := 10 / zoom
		bx0, bx1 := blockOf(minE/mpp), blockOf(maxE/mpp)
		by0, by1 := blockOf(-maxN/mpp), blockOf(-minN/mpp)
		total := (bx1 - bx0 + 1) * (by1 - by0 + 1)
		started := time.Now()

		logger.Log(
			logger.LVL_APP,
			fmt.Sprintf("label blocks: zoom %v, %d blocks", zoom, total),
		)

		var done atomic.Int64

		// progress about every half percent
		every := max(int64(100), total/200)

		for colour := range 4 {
			keys := make(chan Key)
			errs := make(chan error, workers)

			var wg sync.WaitGroup
			for range workers {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for k := range keys {
						if _, err := s.Block(k); err != nil {
							errs <- fmt.Errorf("block %v: %w", k, err)
							return
						}
						if n := done.Add(1); n%every == 0 {
							logger.Log(
								logger.LVL_APP,
								fmt.Sprintf("label blocks: zoom %v, %d of %d (%s)", zoom, n, total, time.Since(started).Round(time.Second)),
							)
						}
					}
				}()
			}

		send:
			for by := by0; by <= by1; by++ {
				for bx := bx0; bx <= bx1; bx++ {
					k := Key{Zoom: zoom, BX: bx, BY: by}
					if k.colour() != colour {
						continue
					}
					if include != nil {
						size := BlockPixels * mpp
						west, north := float64(bx)*size, -float64(by)*size
						if !include(west, north-size, west+size, north) {
							if n := done.Add(1); n%every == 0 {
								logger.Log(
									logger.LVL_APP,
									fmt.Sprintf("label blocks: zoom %v, %d of %d (%s)", zoom, n, total, time.Since(started).Round(time.Second)),
								)
							}
							continue
						}
					}
					select {
					case keys <- k:
					case err := <-errs:
						errs <- err
						break send
					}
				}
			}
			close(keys)
			wg.Wait()

			select {
			case err := <-errs:
				return err
			default:
			}
		}

		logger.Log(
			logger.LVL_APP,
			fmt.Sprintf("label blocks: zoom %v done, %d blocks in %s", zoom, total, time.Since(started).Round(time.Second)),
		)
	}

	return nil
}
