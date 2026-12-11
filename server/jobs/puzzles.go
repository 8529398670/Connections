package jobs

import (
	context "context"
	errors "errors"
	fmt "fmt"
	sort "sort"
	sync "sync"
	time "time"

	config "connections/server/config"
	db "connections/server/db"
	instances "connections/server/instances"
	models "connections/server/models"
	puzzles "connections/server/puzzles"
	webhooks "connections/server/webhooks"
)

// PuzzleSyncName is the job's name on the owner's Jobs screen.
const PuzzleSyncName = "puzzles-sync"

// puzzleSyncCheck is how often the job wakes. puzzles.interval_hours decides
// whether a wake-up downloads anything, so changing it needs no restart.
const puzzleSyncCheck = 10 * time.Minute

// PuzzleSync keeps every instance's library current from the public archive:
// it downloads the list once for the whole container, adds to each active
// instance the days its library does not have, and reloads the copy that
// instance's public routes serve. Control has no library and is skipped. A
// day that already has a board is left alone, so a board an admin imported
// or fixed is never overwritten. A failed download leaves every library as
// it was.
//
// The archive is public, not any instance's data, so the download and the
// last list it gave are kept once for the container. When the archive is
// unchanged (a 304), the last list is imported again, so an instance made
// since the last download still gets the boards; importing it again into an
// instance that has them changes nothing. One instance failing is reported
// and the others still run.
func PuzzleSync( registry *Registry , manager *instances.Manager , settings *config.Holder , dispatcher *webhooks.Dispatcher , reload func( scope string , store *db.Store ) error ) {
	fetcher := puzzles.NewFetcher()
	var last_attempt time.Time
	var mu sync.Mutex
	var archive []puzzles.Raw
	registry.Register( PuzzleSyncName , puzzleSyncCheck , func() ( note string , err error ) {
		mu.Lock()
		defer mu.Unlock()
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
		if unchanged == false { archive = entries }
		if len( archive ) == 0 {
			note = "archive unchanged"
			return
		}

		added , ran := 0 , 0
		failures := manager.Each( func( instance instances.Instance , store *db.Store ) ( run_err error ) {
			report , run_err := models.ImportPuzzles( store , archive , false )
			if run_err != nil { return }
			ran += 1
			added += report.Added
			if report.Added == 0 { return }
			if run_err = reload( instance.IID , store ); run_err != nil { return }
			if dispatcher != nil {
				dispatcher.Emit( store , models.EventPuzzlesImported , map[string]any{ "added": report.Added , "replaced": 0 , "source": "archive" } )
			}
			return
		} )
		note = fmt.Sprintf( "added %d in %d instance(s)" , added , ran )
		scopes := make( []string , 0 , len( failures ) )
		for scope := range failures { scopes = append( scopes , scope ) }
		sort.Strings( scopes )
		for _ , scope := range scopes {
			err = errors.Join( err , fmt.Errorf( "%s: %w" , scope , failures[ scope ] ) )
		}
		return
	} )
}
