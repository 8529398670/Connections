// Package puzzles is the shape of a board and the rules a board must meet to
// be playable, plus the in-memory copy of the library the public routes serve.
//
// The boards themselves live in the database (models/puzzle.go). They arrive
// two ways: an admin's import (any JSON list in the shape below), and the
// puzzles-sync job (server/jobs/puzzles.go), which downloads the public
// archive with Fetcher (fetch.go) and adds the days the library lacks.
//
// The server never plays the game. It hands a board to the browser, answers
// included, and the browser checks guesses itself, which is what lets someone
// play signed out.
package puzzles

import (
	json "encoding/json"
	fmt "fmt"
	sort "sort"
	strings "strings"
	sync "sync"
	atomic "sync/atomic"
	time "time"
)

// MaxImportBytes caps one import file. A list of thousands of boards is a
// couple of megabytes; the cap only stops a read without bound.
const MaxImportBytes = 20 * 1024 * 1024

// Group is one category: its difficulty (0 easiest to 3 trickiest), its name,
// and its four words.
type Group struct {
	Level   int      `json:"level" jsonschema_description:"0 easiest to 3 trickiest."`
	Group   string   `json:"group" jsonschema_description:"The category's name, shown when it is solved."`
	Members []string `json:"members" jsonschema_description:"Its four words."`
}

func ( Group ) APIName() ( name string ) { name = "PuzzleGroup"; return }

// Puzzle is one day's board. Groups are always in level order, 0 to 3.
type Puzzle struct {
	ID     int     `json:"id"`
	Date   string  `json:"date"`
	Groups []Group `json:"groups"`
}

func ( Puzzle ) APIName() ( name string ) { name = "Puzzle"; return }

// RawGroup is one group as an import gives it. Every field is optional here,
// so a board missing one is dropped by Normalize rather than refusing the
// whole import.
type RawGroup struct {
	Level   int      `json:"level,omitempty" jsonschema_description:"0 easiest to 3 trickiest. -1, missing, or levels that do not make a set of 0-3 mean list order is difficulty order."`
	Group   string   `json:"group,omitempty" jsonschema_description:"The category's name, shown when it is solved."`
	Members []string `json:"members,omitempty" jsonschema_description:"Exactly four words, unique across the board."`
}

func ( RawGroup ) APIName() ( name string ) { name = "PuzzleImportGroup"; return }

// Raw is one board as an import gives it. Both "answers" (the original file
// format) and "groups" (what GET /api/puzzles/{date} answers) are accepted,
// so an exported board imports again unchanged.
type Raw struct {
	ID      int        `json:"id,omitempty" jsonschema_description:"The puzzle's number, shown beside its date. 1 or more."`
	Date    string     `json:"date,omitempty" jsonschema_description:"YYYY-MM-DD: the day this board is the puzzle of. One board per day."`
	Answers []RawGroup `json:"answers,omitempty" jsonschema_description:"The four groups. Either answers or groups. A board that breaks a rule is skipped and counted as dropped, not refused."`
	Groups  []RawGroup `json:"groups,omitempty" jsonschema_description:"The four groups. Either answers or groups."`
}

func ( Raw ) APIName() ( name string ) { name = "PuzzleImport"; return }

// ParseList reads an import file: a JSON list of boards.
func ParseList( raw []byte ) ( entries []Raw , err error ) {
	if err = json.Unmarshal( raw , &entries ); err != nil {
		err = fmt.Errorf( "not a JSON list of puzzles: %w" , err )
	}
	return
}

// Normalize checks one board and puts its groups in level order. A board that
// cannot be played answers ok false: some files carry boards whose tiles are
// empty strings, and those are skipped rather than the whole file refused.
//
// Levels that are missing or do not make a set of 0-3 fall back to the order
// the groups are listed in.
func Normalize( entry Raw ) ( puzzle *Puzzle , ok bool ) {
	answers := entry.Answers
	if len( answers ) == 0 { answers = entry.Groups }
	if entry.ID <= 0 || len( answers ) != 4 { return }
	if _ , parse_err := time.Parse( "2006-01-02" , entry.Date ); parse_err != nil { return }

	levels_ok := true
	seen_levels := map[int]bool{}
	for _ , answer := range answers {
		if answer.Level < 0 || answer.Level > 3 || seen_levels[ answer.Level ] { levels_ok = false }
		seen_levels[ answer.Level ] = true
	}

	groups := make( []Group , 0 , 4 )
	seen_words := map[string]bool{}
	for index , answer := range answers {
		name := strings.TrimSpace( answer.Group )
		if name == "" || len( name ) > 200 || len( answer.Members ) != 4 { return }
		members := make( []string , 0 , 4 )
		for _ , member := range answer.Members {
			word := strings.TrimSpace( member )
			key := strings.ToUpper( word )
			if word == "" || len( word ) > 100 || seen_words[ key ] { return }
			seen_words[ key ] = true
			members = append( members , word )
		}
		level := answer.Level
		if levels_ok == false { level = index }
		groups = append( groups , Group{ Level: level , Group: name , Members: members } )
	}
	sort.Slice( groups , func( a int , b int ) bool { return groups[ a ].Level < groups[ b ].Level } )

	puzzle = &Puzzle{ ID: entry.ID , Date: entry.Date , Groups: groups }
	ok = true
	return
}

// Set is one copy of the library. It is never modified once built, so readers
// hold it without a lock while an import swaps in the next one.
type Set struct {
	list   []*Puzzle
	byDate map[string]*Puzzle
}

// IndexEntry is one calendar day in the /api/puzzles response.
type IndexEntry struct {
	Date string `json:"date"`
	ID   int    `json:"id"`
}

func ( IndexEntry ) APIName() ( name string ) { name = "PuzzleDay"; return }

// NewSet builds a set from boards that already passed Normalize. An empty
// library is a valid set: the calendar shows no days and the game says so.
func NewSet( list []*Puzzle ) ( set *Set , err error ) {
	set = &Set{ byDate: map[string]*Puzzle{} }
	for _ , puzzle := range list {
		if set.byDate[ puzzle.Date ] != nil { continue }
		set.byDate[ puzzle.Date ] = puzzle
		set.list = append( set.list , puzzle )
	}
	sort.Slice( set.list , func( a int , b int ) bool { return set.list[ a ].Date < set.list[ b ].Date } )

	return
}

func ( set *Set ) Count() int { return len( set.list ) }

// All is every board, oldest first. The slice is shared: do not modify it.
func ( set *Set ) All() []*Puzzle { return set.list }

// ByDate returns nil for a day with no board.
func ( set *Set ) ByDate( date string ) *Puzzle { return set.byDate[ date ] }

// Index is the calendar's view of the whole list, oldest first.
func ( set *Set ) Index() ( first string , latest string , days []IndexEntry ) {
	days = make( []IndexEntry , 0 , len( set.list ) )
	for _ , puzzle := range set.list {
		days = append( days , IndexEntry{ Date: puzzle.Date , ID: puzzle.ID } )
	}
	if len( set.list ) > 0 {
		first = set.list[ 0 ].Date
		latest = set.list[ len( set.list ) - 1 ].Date
	}
	return
}

// Library is the live set. Current is lock-free: an import builds a whole new
// Set and swaps the pointer, so a request never sees half of an update.
type Library struct {
	current atomic.Pointer[Set]
}

func ( library *Library ) Current() ( set *Set ) {
	set = library.current.Load()
	if set == nil { set , _ = NewSet( nil ) }
	return
}

func ( library *Library ) Swap( set *Set ) { library.current.Store( set ) }

// Libraries holds one Library per scope (an instance id). Every instance has
// its own puzzles bucket, so its own library: an import in one instance must
// never show in another. A library remembers which open database it was
// read from (owner, an opaque handle such as the *db.Store): when the
// instance's database is reopened, after a restore for example, the next
// reader loads it again rather than serving what the old one held.
type Libraries struct {
	mu      sync.Mutex
	byScope map[string]*scopedLibrary
}

type scopedLibrary struct {
	owner   any
	library *Library
}

// For is the library of scope as read from owner. loaded is false when it
// has not been read from owner yet: the caller loads it and calls Swap.
func ( libraries *Libraries ) For( scope string , owner any ) ( library *Library , loaded bool ) {
	libraries.mu.Lock()
	defer libraries.mu.Unlock()
	if libraries.byScope == nil { libraries.byScope = map[string]*scopedLibrary{} }
	entry := libraries.byScope[ scope ]
	if entry == nil || entry.owner != owner {
		entry = &scopedLibrary{ owner: owner , library: &Library{} }
		libraries.byScope[ scope ] = entry
	}
	library = entry.library
	loaded = library.current.Load() != nil
	return
}

// Drop forgets scope's library, so the next reader loads it again.
func ( libraries *Libraries ) Drop( scope string ) {
	libraries.mu.Lock()
	defer libraries.mu.Unlock()
	delete( libraries.byScope , scope )
}
