package models

import (
	json "encoding/json"
	errors "errors"
	time "time"

	db "connections/server/db"
	encryption "connections/server/encryption"
)

// What a player keeps, for copy-from and mirrors (user_data.go, mirror.go).
// Every game bucket holds one record per player, keyed by the user id, with
// no id or name of its own, so each part has its own Copy and, where the
// records should follow, its own Mirror over the items inside the record:
// saved games and results by the puzzle's date, the Random deck as one item.
//
// The puzzle library is everyone's, so it is never copied. Game switches and
// the admin's per-player features are copied only to an account with none,
// and not mirrored.
func init() {
	RegisterUserDataNotCopied( "puzzles" , "the puzzle library is shared by every player: every account already plays the same boards" )
	RegisterUserData( UserData{ Name: "saved_games" , Copy: copySavedGames , Export: exportSavedGames , Import: importSavedGames , Left: leftSavedGames , Mirror: savedGamesMirror{} } )
	RegisterUserData( UserData{ Name: "results" , Copy: copyResults , Export: exportResults , Import: importResults , Left: leftResults , Mirror: resultsMirror{} } )
	RegisterUserData( UserData{ Name: "random_deck" , Copy: copyRandomDeck , Export: exportRandomDeck , Import: importRandomDeck , Left: leftRandomDeck , Mirror: randomDeckMirror{} } )
	RegisterUserData( UserData{ Name: "game_settings" , Copy: copyGameSettings , Export: exportGameSettings , Import: importGameSettings , Left: leftGameSettings , NotMirrored: "game switches are how a person likes to play, not what they made" } )
	RegisterUserData( UserData{ Name: "game_features" , Copy: copyGameFeatures , Export: exportGameFeatures , Import: importGameFeatures , Left: leftGameFeatures , NotMirrored: "set by an admin for each player" } )
}

func savedGamesTx( tx *db.Tx , user_id uint64 ) ( record *SavedGames , found bool , err error ) {
	record = newSavedGames()
	err = tx.Get( db.BucketGames , encryption.Uint64ToBytes( user_id ) , record )
	if errors.Is( err , db.ErrNotFound ) {
		record , err = newSavedGames() , nil
		return
	}
	if err != nil { return }
	found = true
	if record.Games == nil { record.Games = map[ string ]*SavedGame{} }
	return
}

func resultLogTx( tx *db.Tx , user_id uint64 ) ( log *ResultLog , found bool , err error ) {
	log = &ResultLog{}
	err = tx.Get( db.BucketResults , encryption.Uint64ToBytes( user_id ) , log )
	if errors.Is( err , db.ErrNotFound ) {
		log , err = &ResultLog{} , nil
		return
	}
	found = err == nil
	return
}

func randomDeckTx( tx *db.Tx , user_id uint64 ) ( deck *RandomDeck , found bool , err error ) {
	deck = &RandomDeck{}
	err = tx.Get( db.BucketRandom , encryption.Uint64ToBytes( user_id ) , deck )
	if errors.Is( err , db.ErrNotFound ) {
		deck , err = &RandomDeck{} , nil
		return
	}
	found = err == nil
	if deck.Seen == nil { deck.Seen = []string{} }
	return
}

// --- copy ---------------------------------------------------------------------

// copySavedGames gives to each of from's saved boards, unless to's copy of
// that board was played more recently. to keeps its current board; one with
// none takes from's.
func copySavedGames( tx *db.Tx , from *User , to *User , ids *IDMap , options CopyOptions ) ( report PartReport , err error ) {
	theirs , found , err := savedGamesTx( tx , from.ID )
	if err != nil || found == false || len( theirs.Games ) == 0 { return }
	mine , _ , err := savedGamesTx( tx , to.ID )
	if err != nil { return }
	for id , game := range theirs.Games {
		if existing := mine.Games[ id ]; existing != nil && existing.UpdatedAt >= game.UpdatedAt {
			report.Skipped++
			continue
		}
		copied := *game
		mine.Games[ id ] = &copied
		report.Copied++
	}
	if mine.CurrentID == "" && mine.Games[ theirs.CurrentID ] != nil { mine.CurrentID = theirs.CurrentID }
	if report.Copied == 0 { return }
	pruneSavedGames( mine )
	err = tx.Put( db.BucketGames , encryption.Uint64ToBytes( to.ID ) , mine )
	return
}

// copyResults gives to the result of every board from finished that to has
// not: a board has one result, the first, so to's own stands.
func copyResults( tx *db.Tx , from *User , to *User , ids *IDMap , options CopyOptions ) ( report PartReport , err error ) {
	theirs , found , err := resultLogTx( tx , from.ID )
	if err != nil || found == false || len( theirs.Results ) == 0 { return }
	mine , _ , err := resultLogTx( tx , to.ID )
	if err != nil { return }
	seen := map[ string ]bool{}
	for _ , result := range mine.Results { seen[ result.GameID ] = true }
	for _ , result := range theirs.Results {
		if seen[ result.GameID ] {
			report.Skipped++
			continue
		}
		seen[ result.GameID ] = true
		mine.Results = append( mine.Results , result )
		report.Copied++
	}
	if report.Copied == 0 { return }
	if overflow := len( mine.Results ) - MaxResults; overflow > 0 {
		mine.Results = append( []Result( nil ) , mine.Results[ overflow: ]... )
	}
	err = tx.Put( db.BucketResults , encryption.Uint64ToBytes( to.ID ) , mine )
	return
}

// copyRandomDeck folds from's Random deck into to's, by the rule two devices
// use (mergeDecks), so to is not dealt boards from already dealt.
func copyRandomDeck( tx *db.Tx , from *User , to *User , ids *IDMap , options CopyOptions ) ( report PartReport , err error ) {
	theirs , found , err := randomDeckTx( tx , from.ID )
	if err != nil || found == false { return }
	mine , had , err := randomDeckTx( tx , to.ID )
	if err != nil { return }
	merged := mergeDecks( *mine , *theirs )
	if had { report.Merged = 1 } else { report.Copied = 1 }
	err = tx.Put( db.BucketRandom , encryption.Uint64ToBytes( to.ID ) , &merged )
	return
}

// copyGameSettings gives to from's game switches only when to has saved none.
func copyGameSettings( tx *db.Tx , from *User , to *User , ids *IDMap , options CopyOptions ) ( report PartReport , err error ) {
	report , err = copyWhenNone( tx , db.BucketGameSettings , from , to , func() any { return &Settings{} } )
	return
}

// copyGameFeatures gives to the features an admin set for from (hints, the
// "N missing" alert, Unlimited guessing) only when to has none set.
func copyGameFeatures( tx *db.Tx , from *User , to *User , ids *IDMap , options CopyOptions ) ( report PartReport , err error ) {
	report , err = copyWhenNone( tx , db.BucketPlayerFeatures , from , to , func() any { return &PlayerFeatures{} } )
	return
}

func copyWhenNone( tx *db.Tx , bucket string , from *User , to *User , newItem func() any ) ( report PartReport , err error ) {
	theirs := newItem()
	if err = tx.Get( bucket , encryption.Uint64ToBytes( from.ID ) , theirs ); err != nil {
		if errors.Is( err , db.ErrNotFound ) { err = nil }
		return
	}
	mine := newItem()
	get_err := tx.Get( bucket , encryption.Uint64ToBytes( to.ID ) , mine )
	if get_err == nil {
		report.Skipped = 1
		return
	}
	if errors.Is( get_err , db.ErrNotFound ) == false {
		err = get_err
		return
	}
	report.Copied = 1
	err = tx.Put( bucket , encryption.Uint64ToBytes( to.ID ) , theirs )
	return
}

// --- mirrors ------------------------------------------------------------------

// mirrorJSON marshals values that cannot fail to: strings, numbers, times and
// the game's own records.
func mirrorJSON( value any ) ( raw json.RawMessage ) {
	raw , _ = json.Marshal( value )
	return
}

// savedGamesMirror keeps saved boards in step, one item per puzzle date. A
// board's updated_at (the client's clock, in milliseconds) is given to the
// engine as a time, so the later move wins a two-way conflict. A copy is not
// made current, and the record is not pruned here: the player's next save
// prunes it, and the mirror carries that delete like any other.
type savedGamesMirror struct{}

func ( savedGamesMirror ) MirrorFields() ( fields MirrorFields ) {
	fields = MirrorFields{ NameField: "-" }
	return
}

func savedGameRecord( game *SavedGame ) ( record MirrorRecord ) {
	record = MirrorRecord{
		"id":         mirrorJSON( game.ID ),
		"updated_at": mirrorJSON( time.UnixMilli( game.UpdatedAt ).UTC() ),
		"game":       mirrorJSON( game ),
	}
	return
}

func ( savedGamesMirror ) MirrorList( tx *db.Tx , user *User ) ( records map[ string ]MirrorRecord , err error ) {
	records = map[ string ]MirrorRecord{}
	saved , _ , err := savedGamesTx( tx , user.ID )
	if err != nil { return }
	for id , game := range saved.Games { records[ id ] = savedGameRecord( game ) }
	return
}

func ( savedGamesMirror ) MirrorWrite( tx *db.Tx , user *User , id string , record MirrorRecord , sync *MirrorSync ) ( new_id string , stored MirrorRecord , err error ) {
	game := &SavedGame{}
	if err = json.Unmarshal( record[ "game" ] , game ); err != nil { return }
	first := id == ""
	if first { id = game.ID }
	if ValidGameID( id ) == false || ValidGameState( game.State ) == false {
		err = ErrMirrorSkip
		return
	}
	game.ID = id
	saved , _ , err := savedGamesTx( tx , user.ID )
	if err != nil { return }
	new_id = id
	// A first copy of a board this account already played more recently
	// keeps its own: the latest move wins. Over a linked copy the engine has
	// already decided which side wins.
	if existing := saved.Games[ id ]; first && existing != nil && existing.UpdatedAt > game.UpdatedAt {
		stored = savedGameRecord( existing )
		return
	}
	saved.Games[ id ] = game
	if err = tx.Put( db.BucketGames , encryption.Uint64ToBytes( user.ID ) , saved ); err != nil { return }
	stored = savedGameRecord( game )
	return
}

func ( savedGamesMirror ) MirrorDelete( tx *db.Tx , user *User , record MirrorRecord , sync *MirrorSync ) ( err error ) {
	var id string
	json.Unmarshal( record[ "id" ] , &id )
	saved , found , err := savedGamesTx( tx , user.ID )
	if err != nil || found == false || saved.Games[ id ] == nil { return }
	delete( saved.Games , id )
	if saved.CurrentID == id { saved.CurrentID = "" }
	err = tx.Put( db.BucketGames , encryption.Uint64ToBytes( user.ID ) , saved )
	return
}

// resultsMirror keeps finished boards' results in step, one item per puzzle
// date. A board has one result, the first: a copy never replaces a result
// the account already has for that board.
type resultsMirror struct{}

func ( resultsMirror ) MirrorFields() ( fields MirrorFields ) {
	fields = MirrorFields{ NameField: "-" }
	return
}

func resultRecord( result Result ) ( record MirrorRecord ) {
	record = MirrorRecord{
		"id":     mirrorJSON( result.GameID ),
		"result": mirrorJSON( result ),
	}
	return
}

func ( resultsMirror ) MirrorList( tx *db.Tx , user *User ) ( records map[ string ]MirrorRecord , err error ) {
	records = map[ string ]MirrorRecord{}
	log , _ , err := resultLogTx( tx , user.ID )
	if err != nil { return }
	for _ , result := range log.Results { records[ result.GameID ] = resultRecord( result ) }
	return
}

func ( resultsMirror ) MirrorWrite( tx *db.Tx , user *User , id string , record MirrorRecord , sync *MirrorSync ) ( new_id string , stored MirrorRecord , err error ) {
	result := Result{}
	if err = json.Unmarshal( record[ "result" ] , &result ); err != nil { return }
	if id == "" { id = result.GameID }
	result.GameID = id
	if ValidResult( &result ) == false {
		err = ErrMirrorSkip
		return
	}
	log , _ , err := resultLogTx( tx , user.ID )
	if err != nil { return }
	new_id = id
	for _ , existing := range log.Results {
		if existing.GameID == id {
			stored = resultRecord( existing )
			return
		}
	}
	log.Results = append( log.Results , result )
	if overflow := len( log.Results ) - MaxResults; overflow > 0 {
		log.Results = append( []Result( nil ) , log.Results[ overflow: ]... )
	}
	if err = tx.Put( db.BucketResults , encryption.Uint64ToBytes( user.ID ) , log ); err != nil { return }
	stored = resultRecord( result )
	return
}

func ( resultsMirror ) MirrorDelete( tx *db.Tx , user *User , record MirrorRecord , sync *MirrorSync ) ( err error ) {
	var id string
	json.Unmarshal( record[ "id" ] , &id )
	log , found , err := resultLogTx( tx , user.ID )
	if err != nil || found == false { return }
	kept := []Result{}
	for _ , result := range log.Results {
		if result.GameID != id { kept = append( kept , result ) }
	}
	if len( kept ) == len( log.Results ) { return }
	log.Results = kept
	err = tx.Put( db.BucketResults , encryption.Uint64ToBytes( user.ID ) , log )
	return
}

// randomDeckMirror keeps the Random deck in step as one item. A write folds
// the incoming deck into the account's own by mergeDecks, the rule two
// devices already use, rather than replacing it.
type randomDeckMirror struct{}

const randomDeckMirrorID = "deck"

func ( randomDeckMirror ) MirrorFields() ( fields MirrorFields ) {
	fields = MirrorFields{ NameField: "-" }
	return
}

func randomDeckRecord( deck *RandomDeck ) ( record MirrorRecord ) {
	record = MirrorRecord{
		"id":    mirrorJSON( randomDeckMirrorID ),
		"cycle": mirrorJSON( deck.Cycle ),
		"seen":  mirrorJSON( deck.Seen ),
	}
	return
}

func ( randomDeckMirror ) MirrorList( tx *db.Tx , user *User ) ( records map[ string ]MirrorRecord , err error ) {
	records = map[ string ]MirrorRecord{}
	deck , found , err := randomDeckTx( tx , user.ID )
	if err != nil || found == false { return }
	records[ randomDeckMirrorID ] = randomDeckRecord( deck )
	return
}

func ( randomDeckMirror ) MirrorWrite( tx *db.Tx , user *User , id string , record MirrorRecord , sync *MirrorSync ) ( new_id string , stored MirrorRecord , err error ) {
	incoming := &RandomDeck{}
	if err = json.Unmarshal( record[ "cycle" ] , &incoming.Cycle ); err != nil { return }
	if err = json.Unmarshal( record[ "seen" ] , &incoming.Seen ); err != nil { return }
	if ValidRandomDeck( incoming ) == false {
		err = ErrMirrorSkip
		return
	}
	mine , _ , err := randomDeckTx( tx , user.ID )
	if err != nil { return }
	merged := mergeDecks( *mine , *incoming )
	if err = tx.Put( db.BucketRandom , encryption.Uint64ToBytes( user.ID ) , &merged ); err != nil { return }
	new_id , stored = randomDeckMirrorID , randomDeckRecord( &merged )
	return
}

func ( randomDeckMirror ) MirrorDelete( tx *db.Tx , user *User , record MirrorRecord , sync *MirrorSync ) ( err error ) {
	err = tx.Delete( db.BucketRandom , encryption.Uint64ToBytes( user.ID ) )
	return
}
