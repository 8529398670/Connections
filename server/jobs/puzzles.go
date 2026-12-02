package jobs

import (
	context "context"
	fmt "fmt"
	time "time"

	config "connections/server/config"
	db "connections/server/db"
	models "connections/server/models"
	puzzles "connections/server/puzzles"
	webhooks "connections/server/webhooks"
)

// PuzzleSyncName is the job's name on the owner's Jobs screen.
const PuzzleSyncName = "puzzles-sync"

// puzzleSyncCheck is how often the job wakes. puzzles.interval_hours decides
// whether a wake-up downloads anything, so changing it needs no restart.
const puzzleSyncCheck = 10 * time.Minute

// PuzzleSync keeps the library current from the public archive: it downloads
// the list, adds the days the library does not have, and reloads the copy the
// public routes serve. A day that already has a board is left alone, so a
// board an admin imported or fixed is never overwritten. A failed download
// leaves the library as it was.
func PuzzleSync( registry *Registry , store *db.Store , settings *config.Holder , dispatcher *webhooks.Dispatcher , reload func() error ) {
	fetcher := puzzles.NewFetcher()
	var last_attempt time.Time
	registry.Register( PuzzleSyncName , puzzleSyncCheck , func() ( note string , err error ) {
		cfg := settings.Get()
		if cfg.Puzzles.Enabled == false {
			note = "off"
			return
		}
		if time.Since( last_attempt ) < cfg.Puzzles.Interval {
			note = "not due"
			return
		}
		last_attempt = time.Now()

		ctx , cancel := context.WithTimeout( context.Background() , 2 * time.Minute )
		defer cancel()
		entries , unchanged , err := fetcher.Fetch( ctx , cfg.Puzzles.URL )
		if err != nil {
			last_attempt = time.Time{}
			return
		}
		if unchanged {
			note = "archive unchanged"
			return
		}
		report , err := models.ImportPuzzles( store , entries , false )
		if err != nil { return }
		note = fmt.Sprintf( "added %d, kept %d, dropped %d" , report.Added , report.Kept , report.Dropped )
		if report.Added == 0 { return }
		if err = reload(); err != nil { return }
		if dispatcher != nil {
			dispatcher.Emit( models.EventPuzzlesImported , map[string]any{ "added": report.Added , "replaced": 0 , "source": "archive" } )
		}
		return
	} )
}
