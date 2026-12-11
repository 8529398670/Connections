package routes

import (
	fiber "github.com/gofiber/fiber/v3"

	logs "connections/server/logs"
	models "connections/server/models"
	security "connections/server/security"
)

// What an admin does with a player's game: switch features on or off, and
// read their results. Both follow the owner ladder (models.MayActOn).

type setGameFeaturesRequest struct {
	userIDPath
	Hints            *bool `json:"hints,omitempty" jsonschema_description:"false takes the Hints button away from this player."`
	MissingHint      *int  `json:"missing_hint,omitempty" jsonschema:"minimum=0,maximum=3" jsonschema_description:"How close a wrong guess must be to a group for the page to say N missing: 0 never, 3 always." error:"missing_hint must be 0-3"`
	UnlimitedGuesses *bool `json:"unlimited_guesses,omitempty" jsonschema_description:"Whether the player may switch on Unlimited guessing."`
}

type setGameFeaturesReply struct {
	Ok       bool                      `json:"ok"`
	Features models.PlayerFeaturesView `json:"features" jsonschema_description:"What the player has now."`
}

type userResultsReply struct {
	User    teamMember      `json:"user"`
	Results []models.Result `json:"results" jsonschema_description:"Every board the player finished, oldest first."`
}

// setGameFeatures changes one player's game features; their game page reads
// the result from GET /api/connections/settings on its next load.
//
// @route("POST /api/admin/users/{user_id}/game-features", summary="Set a player's game features",
//     tag="Admin", role=ADMIN, errors=(404,),
//     description="Change what one account may use in the game: hints on or off, missing_hint (0 never to 3 "
//         "always: how close a wrong guess must be for the page to say N missing) and unlimited_guesses. "
//         "Send at least one; the rest stay as they are. Only the owner does this to an admin, and nobody "
//         "to the owner.",
//     mcp="admin_set_game_features",
// )
func ( handlers *Handlers ) setGameFeatures( c fiber.Ctx , in *setGameFeaturesRequest ) ( reply *setGameFeaturesReply , err error ) {
	if in.Hints == nil && in.MissingHint == nil && in.UnlimitedGuesses == nil {
		err = refuse( fiber.StatusBadRequest , "nothing to change" )
		return
	}
	if in.MissingHint != nil && ( *in.MissingHint < 0 || *in.MissingHint > models.MaxMissingHint ) {
		err = refuse( fiber.StatusBadRequest , "missing_hint must be 0-3" )
		return
	}
	features , set_err := models.SetPlayerFeatures( handlers.store( c ) , security.UserFrom( c ).ID , in.UserID , models.FeatureChange{
		Hints:            in.Hints,
		MissingHint:      in.MissingHint,
		UnlimitedGuesses: in.UnlimitedGuesses,
	} )
	if refused := actOnRefusal( set_err , "change the game features of" ); refused != nil {
		err = refused
		return
	}
	view := features.View()
	handlers.audit( c , logs.KindAdmin , "changed an account's game features" , fiber.Map{ "user_id": in.UserID , "hints": view.Hints , "missing_hint": view.MissingHint , "unlimited_guesses": view.UnlimitedGuesses } )
	reply = &setGameFeaturesReply{ Ok: true , Features: view }
	return
}

// getUserResults is the same list the player's own stats are built from.
//
// @route("GET /api/admin/users/{user_id}/results", summary="A player's results",
//     tag="Admin", role=ADMIN, errors=(404,),
//     description="Every board one account has finished, oldest first, with the account's id and name. "
//         "Follows the owner ladder: nobody reads the owner's this way, and only the owner reads another "
//         "admin's.",
//     mcp="admin_user_results", read_only=True,
// )
func ( handlers *Handlers ) getUserResults( c fiber.Ctx , in *userIDPath ) ( reply *userResultsReply , err error ) {
	if refused := actOnRefusal( models.MayActOn( handlers.store( c ) , security.UserFrom( c ).ID , in.UserID ) , "read the results of" ); refused != nil {
		err = refused
		return
	}
	user , get_err := models.GetUser( handlers.store( c ) , in.UserID )
	if get_err != nil {
		err = refuse( fiber.StatusNotFound , "no such user" )
		return
	}
	results , err := models.GetResults( handlers.store( c ) , user.ID )
	if err != nil { return }
	reply = &userResultsReply{ User: teamMember{ ID: user.ID , DisplayName: user.DisplayName } , Results: results }
	return
}
