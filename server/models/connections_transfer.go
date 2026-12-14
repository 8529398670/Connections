package models

import (
	errors "errors"
	sort "sort"

	db "connections/server/db"
	encryption "connections/server/encryption"
)

// Moving a player to another instance or server (spec AUTH-81 to AUTH-89):
// Export, Import and Left for each of the game's parts. Every part is one
// player's alone (a game bucket holds one record per player), so all of it
// moves: the source's records go in the bundle, the target takes them as a
// copy does (connections_user_data.go: the later move on a board wins, a
// board's first result stands, decks fold together, switches and features
// only fill an account that has none), and Left removes them at the source
// once the account is deleted as moved.
//
// The puzzle library is shared and stays behind. Saved games are keyed by the
// puzzle's date and results carry the date and the puzzle's number, both
// from the puzzle's own data, so they mean the same board in every instance:
// nothing is renumbered, and a board the target has not imported yet simply
// plays when it arrives, as a copy leaves it.

// savedGameLine is one saved board: the game, and whether it was current.
type savedGameLine struct {
	SavedGame
	Current bool `json:"current,omitempty"`
}

func exportSavedGames( tx *db.Tx , user *User , out *PartWriter ) ( err error ) {
	saved , found , err := savedGamesTx( tx , user.ID )
	if err != nil || found == false { return }
	// By id, so both passes of an export write the same lines in the same
	// order (a map has none).
	ids := make( []string , 0 , len( saved.Games ) )
	for id := range saved.Games { ids = append( ids , id ) }
	sort.Strings( ids )
	for _ , id := range ids {
		if err = out.Write( savedGameLine{ SavedGame: *saved.Games[ id ] , Current: id == saved.CurrentID } ); err != nil { return }
	}
	return
}

func importSavedGames( tx *db.Tx , user *User , in *PartReader , ids *IDMap , options CopyOptions ) ( report PartReport , err error ) {
	mine , _ , err := savedGamesTx( tx , user.ID )
	if err != nil { return }
	current := ""
	line := &savedGameLine{}
	for in.Next( line ) {
		if ValidGameID( line.ID ) == false || ValidGameState( line.State ) == false {
			err = BadBundle( "saved_games: not a saved board" )
			return
		}
		if existing := mine.Games[ line.ID ]; existing != nil && existing.UpdatedAt >= line.UpdatedAt {
			report.Skipped++
			continue
		}
		game := line.SavedGame
		mine.Games[ game.ID ] = &game
		if line.Current { current = game.ID }
		report.Copied++
	}
	if in.Err() != nil || report.Copied == 0 { return }
	if mine.CurrentID == "" && current != "" { mine.CurrentID = current }
	pruneSavedGames( mine )
	err = tx.Put( db.BucketGames , encryption.Uint64ToBytes( user.ID ) , mine )
	return
}

func leftSavedGames( tx *db.Tx , user *User ) ( err error ) {
	err = tx.Delete( db.BucketGames , encryption.Uint64ToBytes( user.ID ) )
	return
}

func exportResults( tx *db.Tx , user *User , out *PartWriter ) ( err error ) {
	log , found , err := resultLogTx( tx , user.ID )
	if err != nil || found == false { return }
	for _ , result := range log.Results {
		if err = out.Write( result ); err != nil { return }
	}
	return
}

func importResults( tx *db.Tx , user *User , in *PartReader , ids *IDMap , options CopyOptions ) ( report PartReport , err error ) {
	mine , _ , err := resultLogTx( tx , user.ID )
	if err != nil { return }
	seen := map[ string ]bool{}
	for _ , result := range mine.Results { seen[ result.GameID ] = true }
	result := Result{}
	for in.Next( &result ) {
		if ValidResult( &result ) == false {
			err = BadBundle( "results: not a result" )
			return
		}
		if seen[ result.GameID ] {
			report.Skipped++
			continue
		}
		seen[ result.GameID ] = true
		mine.Results = append( mine.Results , result )
		report.Copied++
		result = Result{}
	}
	if in.Err() != nil || report.Copied == 0 { return }
	if overflow := len( mine.Results ) - MaxResults; overflow > 0 {
		mine.Results = append( []Result( nil ) , mine.Results[ overflow: ]... )
	}
	err = tx.Put( db.BucketResults , encryption.Uint64ToBytes( user.ID ) , mine )
	return
}

func leftResults( tx *db.Tx , user *User ) ( err error ) {
	err = tx.Delete( db.BucketResults , encryption.Uint64ToBytes( user.ID ) )
	return
}

func exportRandomDeck( tx *db.Tx , user *User , out *PartWriter ) ( err error ) {
	deck , found , err := randomDeckTx( tx , user.ID )
	if err != nil || found == false { return }
	err = out.Write( deck )
	return
}

// importRandomDeck folds the bundle's deck into the account's own by the rule
// two devices use, as a copy does.
func importRandomDeck( tx *db.Tx , user *User , in *PartReader , ids *IDMap , options CopyOptions ) ( report PartReport , err error ) {
	mine , had , err := randomDeckTx( tx , user.ID )
	if err != nil { return }
	incoming := &RandomDeck{}
	merged := *mine
	taken := false
	for in.Next( incoming ) {
		if incoming.Seen == nil { incoming.Seen = []string{} }
		if ValidRandomDeck( incoming ) == false {
			err = BadBundle( "random_deck: not a deck" )
			return
		}
		merged = mergeDecks( merged , *incoming )
		taken = true
		if had { report.Merged++ } else { report.Copied++ ; had = true }
		incoming = &RandomDeck{}
	}
	if in.Err() != nil || taken == false { return }
	err = tx.Put( db.BucketRandom , encryption.Uint64ToBytes( user.ID ) , &merged )
	return
}

func leftRandomDeck( tx *db.Tx , user *User ) ( err error ) {
	err = tx.Delete( db.BucketRandom , encryption.Uint64ToBytes( user.ID ) )
	return
}

func exportGameSettings( tx *db.Tx , user *User , out *PartWriter ) ( err error ) {
	settings := &Settings{}
	err = tx.Get( db.BucketGameSettings , encryption.Uint64ToBytes( user.ID ) , settings )
	if errors.Is( err , db.ErrNotFound ) { err = nil ; return }
	if err != nil { return }
	err = out.Write( settings )
	return
}

// importGameSettings gives the account the bundle's switches only when it
// has saved none, as a copy does.
func importGameSettings( tx *db.Tx , user *User , in *PartReader , ids *IDMap , options CopyOptions ) ( report PartReport , err error ) {
	report , err = importWhenNone( tx , db.BucketGameSettings , user , in , "game_settings" , func() any { return &Settings{} } , func( item any ) bool {
		return ValidSettings( item.( *Settings ).Values )
	} )
	return
}

func leftGameSettings( tx *db.Tx , user *User ) ( err error ) {
	err = tx.Delete( db.BucketGameSettings , encryption.Uint64ToBytes( user.ID ) )
	return
}

func exportGameFeatures( tx *db.Tx , user *User , out *PartWriter ) ( err error ) {
	features := &PlayerFeatures{}
	err = tx.Get( db.BucketPlayerFeatures , encryption.Uint64ToBytes( user.ID ) , features )
	if errors.Is( err , db.ErrNotFound ) { err = nil ; return }
	if err != nil { return }
	err = out.Write( features )
	return
}

// importGameFeatures gives the account the features an admin set for the
// source only when it has none set, as a copy does.
func importGameFeatures( tx *db.Tx , user *User , in *PartReader , ids *IDMap , options CopyOptions ) ( report PartReport , err error ) {
	report , err = importWhenNone( tx , db.BucketPlayerFeatures , user , in , "game_features" , func() any { return &PlayerFeatures{} } , func( item any ) bool {
		level := item.( *PlayerFeatures ).MissingHint
		return level == nil || ( *level >= 0 && *level <= MaxMissingHint )
	} )
	return
}

func leftGameFeatures( tx *db.Tx , user *User ) ( err error ) {
	err = tx.Delete( db.BucketPlayerFeatures , encryption.Uint64ToBytes( user.ID ) )
	return
}

// importWhenNone reads the bundle's one record of a per-player bucket and
// stores it unless the account already has one. The record is checked
// whether or not the account takes it.
func importWhenNone( tx *db.Tx , bucket string , user *User , in *PartReader , part string , newItem func() any , valid func( item any ) bool ) ( report PartReport , err error ) {
	key := encryption.Uint64ToBytes( user.ID )
	get_err := tx.Get( bucket , key , newItem() )
	if get_err != nil && errors.Is( get_err , db.ErrNotFound ) == false {
		err = get_err
		return
	}
	exists := get_err == nil
	item := newItem()
	for in.Next( item ) {
		if valid( item ) == false {
			err = BadBundle( part + ": not a valid record" )
			return
		}
		if exists {
			report.Skipped++
		} else {
			if err = tx.Put( bucket , key , item ); err != nil { return }
			exists = true
			report.Copied++
		}
		item = newItem()
	}
	return
}
