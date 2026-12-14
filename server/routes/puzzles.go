package routes

import (
	io "io"
	regexp "regexp"
	time "time"

	fiber "github.com/gofiber/fiber/v3"

	apidoc "connections/server/apidoc"
	logs "connections/server/logs"
	models "connections/server/models"
	puzzles "connections/server/puzzles"
	security "connections/server/security"
)

// The boards. The two reads are public, because anyone can play signed out.
// A board goes to the browser with its answers: the browser checks every
// guess itself, so nothing here is a secret worth a round trip per guess.
//
// The library is filled only by an admin's import.

var puzzleDatePattern = regexp.MustCompile( `^\d{4}-\d{2}-\d{2}$` )

type puzzleIndexReply struct {
	// First and Latest are empty while the library is empty.
	First   string               `json:"first"`
	Latest  string               `json:"latest"`
	Puzzles []puzzles.IndexEntry `json:"puzzles"`
}

// listPuzzles is the calendar's map of which days have a board.
//
// @route("GET /api/puzzles", summary="Which days have a puzzle",
//     tag="Puzzles", access=PUBLIC,
//     description="Every day with a board, oldest first: its date and number. first and latest are the "
//         "oldest and newest dates, empty while the library is empty.",
// )
func ( handlers *Handlers ) listPuzzles( c fiber.Ctx , in *apidoc.None ) ( reply *puzzleIndexReply , err error ) {
	set , err := handlers.puzzleSet( c )
	if err != nil { return }
	reply = &puzzleIndexReply{}
	reply.First , reply.Latest , reply.Puzzles = set.Index()
	return
}

type puzzleDatePath struct {
	Date string `json:"date" path:"date" jsonschema:"pattern=^\\d{4}-\\d{2}-\\d{2}$" jsonschema_description:"YYYY-MM-DD." error:"invalid date"`
}

// getPuzzle is one day's board, answers included.
//
// @route("GET /api/puzzles/{date}", summary="One day's puzzle",
//     tag="Puzzles", access=PUBLIC, errors=(404,),
//     description="The board for one date: its number and its four groups in difficulty order (level 0 "
//         "easiest to 3 trickiest), each with its name and four words. The answers are included.",
// )
func ( handlers *Handlers ) getPuzzle( c fiber.Ctx , in *puzzleDatePath ) ( reply *puzzles.Puzzle , err error ) {
	if puzzleDatePattern.MatchString( in.Date ) == false {
		err = refuse( fiber.StatusBadRequest , "invalid date" )
		return
	}
	set , err := handlers.puzzleSet( c )
	if err != nil { return }
	reply = set.ByDate( in.Date )
	if reply == nil {
		err = refuse( fiber.StatusNotFound , "no puzzle for that date" )
		return
	}
	return
}

type categoriesReply struct {
	Puzzles []*puzzles.Puzzle `json:"puzzles"`
}

// listCategories is every board's four groups in one list, for the
// Categories screen. It is the same answers getPuzzle hands out a day at a
// time; the browser decides which of them a player has earned the right to see.
//
// @route("GET /api/categories", summary="Every puzzle's categories",
//     tag="Puzzles", access=PUBLIC,
//     description="Every board up to today, oldest first, with its date, number and four groups "
//         "(level 0 easiest to 3 trickiest, name and four words). The answers are included.",
// )
func ( handlers *Handlers ) listCategories( c fiber.Ctx , in *apidoc.None ) ( reply *categoriesReply , err error ) {
	set , err := handlers.puzzleSet( c )
	if err != nil { return }
	today := time.Now().UTC().AddDate( 0 , 0 , 1 ).Format( "2006-01-02" )
	reply = &categoriesReply{ Puzzles: []*puzzles.Puzzle{} }
	for _ , puzzle := range set.All() {
		// A day ahead of UTC covers every time zone's today; the browser
		// drops anything past its own.
		if puzzle.Date > today { break }
		reply.Puzzles = append( reply.Puzzles , puzzle )
	}
	return
}

type importPuzzlesRequest struct {
	FileID  string        `json:"file_id,omitempty" jsonschema:"maxLength=64" jsonschema_description:"A file you uploaded (Files) holding a JSON list of puzzles. Use it for a whole archive, which is too big to send inline."`
	Puzzles []puzzles.Raw `json:"puzzles,omitempty" jsonschema:"maxItems=200" jsonschema_description:"Up to 200 puzzles sent inline, in the same shape as a file's entries." error:"puzzles must be a list of at most 200 boards"`
	Replace bool          `json:"replace,omitempty" jsonschema_description:"Overwrite a date that already has a board. Off, those dates keep theirs."`
}

type importPuzzlesReply struct {
	models.PuzzleImportReport
	// Library is how many boards the library holds after the import.
	Library int `json:"library"`
}

// importPuzzles adds boards to the library from an uploaded file or a short
// inline list. The whole import lands in one transaction.
//
// @route("POST /api/admin/puzzles/import", summary="Import puzzles",
//     tag="Puzzles", role=ADMIN, errors=(404,),
//     description="Add puzzles to the library, from file_id (a JSON list you uploaded through Files) or "
//         "from puzzles (up to 200 inline). Each entry is {id, date, answers or groups: [{level, group, "
//         "members: [4 words]} x4]}. A date that already has a board keeps it unless replace is on. "
//         "Entries that are not playable boards are counted as dropped, not refused.",
//     mcp_note="To write puzzles yourself, send them in puzzles; for a large file, upload it with "
//         "files_start_upload and pass its id as file_id.",
//     mcp="puzzles_import",
// )
func ( handlers *Handlers ) importPuzzles( c fiber.Ctx , in *importPuzzlesRequest ) ( reply *importPuzzlesReply , err error ) {
	if ( in.FileID == "" ) == ( len( in.Puzzles ) == 0 ) {
		err = refuse( fiber.StatusBadRequest , "send file_id or puzzles, one of the two" )
		return
	}
	entries := in.Puzzles
	if in.FileID != "" {
		if entries , err = handlers.readPuzzleFile( c , in.FileID ); err != nil { return }
	}
	report , err := models.ImportPuzzles( handlers.store( c ) , entries , in.Replace )
	if err != nil { return }
	report.Total = len( entries )
	if err = handlers.ReloadPuzzles( security.ScopeFrom( c ) , handlers.store( c ) ); err != nil { return }
	set , err := handlers.puzzleSet( c )
	if err != nil { return }
	library := set.Count()
	detail := fiber.Map{ "added": report.Added , "replaced": report.Replaced , "kept": report.Kept , "dropped": report.Dropped , "library": library }
	if in.FileID != "" { detail[ "file_id" ] = in.FileID }
	handlers.audit( c , logs.KindAdmin , "puzzles imported" , detail )
	if handlers.Webhooks != nil {
		handlers.Webhooks.EmitAs( handlers.store( c ) , webhookActor( c ) , models.EventPuzzlesImported , map[string]any{
			"added": report.Added , "replaced": report.Replaced , "library": library,
		} )
	}
	reply = &importPuzzlesReply{ PuzzleImportReport: report , Library: library }
	return
}

// exportPuzzles hands the whole library back as a file, in the shape the
// import takes, so it can be saved, edited and imported again unchanged.
//
// @route("GET /api/admin/puzzles/export", summary="Export the puzzle library",
//     tag="Puzzles", role=ADMIN,
//     description="Every board in the library as a JSON list, oldest first: {id, date, groups: [{level, "
//         "group, members: [4 words]} x4]}. POST /api/admin/puzzles/import takes the same file back.",
//     mcp_http="Answers a file to save; GET /api/puzzles/{date} reads one board.",
// )
func ( handlers *Handlers ) exportPuzzles( c fiber.Ctx , in *apidoc.None ) ( reply *puzzleExport , err error ) {
	set , err := handlers.puzzleSet( c )
	if err != nil { return }
	list := puzzleExport( set.All() )
	if list == nil { list = puzzleExport{} }
	name := "puzzles-" + time.Now().UTC().Format( "2006-01-02" ) + ".json"
	handlers.audit( c , logs.KindAdmin , "puzzles exported" , fiber.Map{ "library": len( list ) } )
	c.Set( fiber.HeaderContentDisposition , `attachment; filename="`+name+`"` )
	reply = &list
	return
}

// puzzleExport is the whole library, oldest first.
type puzzleExport []*puzzles.Puzzle

// readPuzzleFile opens one of the caller's own finished uploads and parses it.
func ( handlers *Handlers ) readPuzzleFile( c fiber.Ctx , file_id string ) ( entries []puzzles.Raw , err error ) {
	if handlers.filesOn() == false {
		err = refuse( fiber.StatusNotFound , "file uploads are switched off; send puzzles inline" )
		return
	}
	file , get_err := models.GetFile( handlers.store( c ) , file_id )
	if get_err != nil || file.Deleted() || file.UserID != security.UserFrom( c ).ID || file.State != models.FileReady {
		err = refuse( fiber.StatusNotFound , "no such file" )
		return
	}
	if file.Size > puzzles.MaxImportBytes {
		err = refuse( fiber.StatusBadRequest , "that file is too big to be a puzzle list" )
		return
	}
	reader , open_err := models.OpenFile( handlers.store( c ) , file )
	if open_err != nil {
		err = open_err
		return
	}
	defer reader.Close()
	raw , read_err := io.ReadAll( io.LimitReader( reader , puzzles.MaxImportBytes ) )
	if read_err != nil {
		err = read_err
		return
	}
	entries , parse_err := puzzles.ParseList( raw )
	if parse_err != nil {
		err = refuse( fiber.StatusBadRequest , "that file is not a JSON list of puzzles" )
	}
	return
}
