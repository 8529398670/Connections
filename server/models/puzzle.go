package models

import (
	db "connections/server/db"
	puzzles "connections/server/puzzles"
)

// The puzzle library: one record per day in BucketPuzzles, keyed by the
// date. It is filled by an admin's import (routes/puzzles.go) and by the
// puzzles-sync job (jobs/puzzles.go), and read
// once at startup and after each import into a puzzles.Set, which is what
// the public routes serve from.

// PuzzleImportReport is how one puzzle import went (ImportReport is the
// account transfer's).
type PuzzleImportReport struct {
	Added    int `json:"added"`
	Replaced int `json:"replaced"`
	// Kept is boards whose date already had one, left alone because replace
	// was off.
	Kept int `json:"kept"`
	// Dropped is entries that are not playable boards (see puzzles.Normalize),
	// and repeats of a date within the same import.
	Dropped int `json:"dropped"`
	Total   int `json:"total"`
}

// ImportPuzzles writes every playable board in entries. A date that already
// has a board keeps it unless replace is on. All in one transaction, so an
// import either lands whole or not at all.
func ImportPuzzles( store *db.Store , entries []puzzles.Raw , replace bool ) ( report PuzzleImportReport , err error ) {
	err = store.Write( func( tx *db.Tx ) ( tx_err error ) {
		report = PuzzleImportReport{}
		seen := map[string]bool{}
		for _ , entry := range entries {
			puzzle , ok := puzzles.Normalize( entry )
			if ok == false || seen[ puzzle.Date ] {
				report.Dropped += 1
				continue
			}
			seen[ puzzle.Date ] = true
			key := []byte( puzzle.Date )
			existing := &puzzles.Puzzle{}
			get_err := tx.Get( db.BucketPuzzles , key , existing )
			exists := get_err == nil
			if get_err != nil && get_err != db.ErrNotFound {
				tx_err = get_err
				return
			}
			if exists && replace == false {
				report.Kept += 1
				continue
			}
			if tx_err = tx.Put( db.BucketPuzzles , key , puzzle ); tx_err != nil { return }
			if exists { report.Replaced += 1 } else { report.Added += 1 }
		}
		return
	} )
	if err != nil { report = PuzzleImportReport{} }
	return
}

// LoadPuzzleSet reads the whole library into a set the routes can serve.
func LoadPuzzleSet( store *db.Store ) ( set *puzzles.Set , err error ) {
	list := []*puzzles.Puzzle{}
	err = store.ForEach( db.BucketPuzzles ,
		func() any { return &puzzles.Puzzle{} } ,
		func( key []byte , item any ) bool {
			list = append( list , item.( *puzzles.Puzzle ) )
			return true
		} )
	if err != nil { return }
	set , err = puzzles.NewSet( list )
	return
}
