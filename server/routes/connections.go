package routes

import (
	json "encoding/json"
	time "time"

	fiber "github.com/gofiber/fiber/v3"

	apidoc "connections/server/apidoc"
	models "connections/server/models"
	security "connections/server/security"
)

// The connections routes are storage for a signed-in player: settings, games
// in progress, finished results, and what the Random button has dealt. The
// game itself -- checking guesses, hints, scoring -- runs entirely in
// static/js/, and a signed-out player gets the same game with localStorage
// standing in for all of this.
//
// The two lists (games, results) are not paged: the browser reads the whole
// list to build its stats and to pick the newest copy of a board, and each is
// capped (models.MaxSavedGames, models.MaxResults).

type gameSettingsReply struct {
	Settings map[string]any            `json:"settings" jsonschema:"nullable" jsonschema_description:"The player's saved switches, or null when none were ever saved, so the browser pushes its local ones up instead of adopting an empty set."`
	Features models.PlayerFeaturesView `json:"features" jsonschema_description:"What an admin allows this player in the game."`
}

type saveGameSettingsRequest struct {
	Settings map[string]any `json:"settings" jsonschema_description:"Every switch, name to true or false. Names: show_timer, sound_on_solve, dark_mode, unlimited_guessing." error:"unknown setting"`
}

type listGamesReply struct {
	CurrentID string              `json:"current_id" jsonschema_description:"The id of the game the player has open, or empty."`
	Games     []*models.SavedGame `json:"games" jsonschema_description:"Saved games, newest first."`
}

type saveGameRequest struct {
	ID          string          `json:"id" jsonschema_description:"The board's date, YYYY-MM-DD." error:"invalid game id"`
	UpdatedAt   int64           `json:"updated_at" jsonschema:"minimum=1" jsonschema_description:"Unix milliseconds, set by the browser; the newer copy wins. At most a day ahead of the server's clock." error:"invalid updated_at"`
	State       json.RawMessage `json:"state" jsonschema:"type=object" jsonschema_description:"The game state, a JSON object of at most 8 KB the server keeps without reading." error:"invalid game state"`
	MakeCurrent bool            `json:"make_current,omitempty" jsonschema_description:"Also make this the game the player has open."`
}

type saveGameReply struct {
	Ok     bool `json:"ok"`
	Stored bool `json:"stored" jsonschema_description:"false when the server already held a newer copy; the browser adopts that one."`
}

type listResultsReply struct {
	Results []models.Result `json:"results" jsonschema_description:"Every finished board, oldest first."`
}

type addResultsRequest struct {
	Results []models.Result `json:"results" jsonschema:"minItems=1,maxItems=100" jsonschema_description:"1 to 100 finished boards." error:"expected 1-100 results"`
}

type addResultsReply struct {
	Ok    bool `json:"ok"`
	Added int  `json:"added" jsonschema_description:"How many were new; a board already on record keeps its first result."`
}

type randomDeckRequest struct {
	Cycle int      `json:"cycle" jsonschema:"minimum=0,maximum=1000000" jsonschema_description:"Which pass through the archive the browser is on; the higher cycle wins."`
	Seen  []string `json:"seen" jsonschema_description:"Board dates dealt so far this cycle, YYYY-MM-DD, at most 20000."`
}

type randomDeckReply struct {
	Cycle int      `json:"cycle"`
	Seen  []string `json:"seen"`
}

// getGameSettings: settings is null, not {}, for a player who never saved any.
//
// @route("GET /api/connections/settings", summary="Your game settings",
//     tag="Game",
//     description="Your saved game switches (settings, null if you never saved any) and what an admin allows "
//         "you in the game (features: hints, missing_hint, unlimited_guesses).",
//     mcp="game_get_settings", read_only=True,
// )
func ( handlers *Handlers ) getGameSettings( c fiber.Ctx , in *apidoc.None ) ( reply *gameSettingsReply , err error ) {
	user := security.UserFrom( c )
	settings , err := models.GetSettings( handlers.store( c ) , user.ID )
	if err != nil { return }
	features , err := models.GetPlayerFeatures( handlers.store( c ) , user.ID )
	if err != nil { return }
	reply = &gameSettingsReply{ Features: features.View() }
	if settings != nil { reply.Settings = settings.Values }
	return
}

// saveGameSettings replaces the whole set; the dialog always sends every switch.
//
// @route("POST /api/connections/settings", summary="Save your game settings",
//     tag="Game",
//     description="Replace your saved game switches with this set: show_timer, sound_on_solve, dark_mode "
//         "and unlimited_guessing, each true or false. Any other name is refused.",
//     mcp="game_save_settings",
// )
func ( handlers *Handlers ) saveGameSettings( c fiber.Ctx , in *saveGameSettingsRequest ) ( reply *okReply , err error ) {
	if models.ValidSettings( in.Settings ) == false {
		err = refuse( fiber.StatusBadRequest , "unknown setting" )
		return
	}
	if err = models.SaveSettings( handlers.store( c ) , security.UserFrom( c ).ID , in.Settings ); err != nil { return }
	reply = &okReply{ Ok: true }
	return
}

// listGames is the player's whole set: it is small and always wanted together.
//
// @route("GET /api/connections/games", summary="Your saved games",
//     tag="Game",
//     description="Your saved games, newest first, and the id of the one you have open. Each game's state "
//         "is whatever the browser saved.",
//     mcp="game_list_games", read_only=True,
// )
func ( handlers *Handlers ) listGames( c fiber.Ctx , in *apidoc.None ) ( reply *listGamesReply , err error ) {
	record , err := models.GetSavedGames( handlers.store( c ) , security.UserFrom( c ).ID )
	if err != nil { return }
	reply = &listGamesReply{ CurrentID: record.CurrentID , Games: models.SortedSavedGames( record ) }
	return
}

// saveGame keeps the copy with the newer updated_at, so a phone and a laptop
// playing the same board do not trample each other.
//
// @route("POST /api/connections/games", summary="Save a game",
//     tag="Game",
//     description="Save one game in progress, keyed by the board's date. The server keeps whichever copy has "
//         "the newer updated_at (stored says which); make_current also marks it as the game you have open. "
//         "state must be a JSON object of at most 8 KB; updated_at at most a day ahead of the server.",
//     mcp="game_save_game",
// )
func ( handlers *Handlers ) saveGame( c fiber.Ctx , in *saveGameRequest ) ( reply *saveGameReply , err error ) {
	if models.ValidGameID( in.ID ) == false {
		err = refuse( fiber.StatusBadRequest , "invalid game id" )
		return
	}
	if models.ValidGameState( in.State ) == false {
		err = refuse( fiber.StatusBadRequest , "invalid game state" )
		return
	}
	// The timestamp decides which device's copy wins, so one far in the
	// future would freeze a game against every later save. A day of slack
	// covers any honest clock skew.
	latest := time.Now().Add( 24 * time.Hour ).UnixMilli()
	if in.UpdatedAt <= 0 || in.UpdatedAt > latest {
		err = refuse( fiber.StatusBadRequest , "invalid updated_at" )
		return
	}
	stored , err := models.SaveGame( handlers.store( c ) , security.UserFrom( c ).ID , &models.SavedGame{
		ID:        in.ID,
		UpdatedAt: in.UpdatedAt,
		State:     in.State,
	} , in.MakeCurrent )
	if err != nil { return }
	reply = &saveGameReply{ Ok: true , Stored: stored }
	return
}

// listResults is the whole log: the stats are built from all of it.
//
// @route("GET /api/connections/results", summary="Your results",
//     tag="Game",
//     description="Every board you have finished, oldest first: outcome, mistakes, hints, guesses, seconds "
//         "and when. The most it keeps is 5000.",
//     mcp="game_list_results", read_only=True,
// )
func ( handlers *Handlers ) listResults( c fiber.Ctx , in *apidoc.None ) ( reply *listResultsReply , err error ) {
	results , err := models.GetResults( handlers.store( c ) , security.UserFrom( c ).ID )
	if err != nil { return }
	reply = &listResultsReply{ Results: results }
	return
}

// addResults appends the boards it has not seen: a board has one result, its first.
//
// @route("POST /api/connections/results", summary="Add results",
//     tag="Game",
//     description="Add 1 to 100 finished boards. A board that already has a result keeps the first one, so "
//         "sending the same list twice adds nothing. added says how many were new.",
//     mcp="game_add_results",
// )
func ( handlers *Handlers ) addResults( c fiber.Ctx , in *addResultsRequest ) ( reply *addResultsReply , err error ) {
	if len( in.Results ) == 0 || len( in.Results ) > models.MaxResultsPerPost {
		err = refuse( fiber.StatusBadRequest , "expected 1-100 results" )
		return
	}
	for index := range in.Results {
		if models.ValidResult( &in.Results[ index ] ) == false {
			err = refuse( fiber.StatusBadRequest , "invalid result" )
			return
		}
	}
	added , err := models.AddResults( handlers.store( c ) , security.UserFrom( c ).ID , in.Results )
	if err != nil { return }
	reply = &addResultsReply{ Ok: true , Added: added }
	return
}

// getRandomDeck is what the Random button has dealt this player.
//
// @route("GET /api/connections/random", summary="Your random deck",
//     tag="Game",
//     description="Which boards the Random button has already dealt you in this cycle through the archive.",
//     mcp="game_get_random_deck", read_only=True,
// )
func ( handlers *Handlers ) getRandomDeck( c fiber.Ctx , in *apidoc.None ) ( reply *randomDeckReply , err error ) {
	deck , err := models.GetRandomDeck( handlers.store( c ) , security.UserFrom( c ).ID )
	if err != nil { return }
	reply = &randomDeckReply{ Cycle: deck.Cycle , Seen: deck.Seen }
	return
}

// mergeRandomDeck takes a device's whole deck and answers with the merged one;
// see models/connections_random.go for the rule.
//
// @route("POST /api/connections/random", summary="Merge your random deck",
//     tag="Game",
//     description="Fold this device's random deck into the stored one and get the merged deck back: the "
//         "higher cycle wins outright, and decks of the same cycle are combined.",
//     mcp="game_merge_random_deck",
// )
func ( handlers *Handlers ) mergeRandomDeck( c fiber.Ctx , in *randomDeckRequest ) ( reply *randomDeckReply , err error ) {
	incoming := &models.RandomDeck{ Cycle: in.Cycle , Seen: in.Seen }
	if models.ValidRandomDeck( incoming ) == false {
		err = refuse( fiber.StatusBadRequest , "invalid random deck" )
		return
	}
	merged , err := models.MergeRandomDeck( handlers.store( c ) , security.UserFrom( c ).ID , incoming )
	if err != nil { return }
	reply = &randomDeckReply{ Cycle: merged.Cycle , Seen: merged.Seen }
	return
}
