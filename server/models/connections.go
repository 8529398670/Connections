package models

import (
	errors "errors"
	regexp "regexp"

	db "connections/server/db"
	encryption "connections/server/encryption"
)

// The vocabulary shared by every Connections record. The server never plays
// the game -- checking guesses, hints, and scoring all happen in static/js/ --
// so this is only what it needs to refuse malformed input.

// A game id is the puzzle's date: "2026-10-09" is that day's board for
// everyone. Saved games, results, and the random deck are keyed by it, which
// is what makes posting a result idempotent.
var gameIDPattern = regexp.MustCompile( `^\d{4}-\d{2}-\d{2}$` )

func ValidGameID( game_id string ) ( result bool ) {
	result = gameIDPattern.MatchString( game_id )
	return
}

// upsertRecord is db.Store.UpdateValue for a record that may not exist yet: a
// player's first save creates it. newItem makes the empty record mutate starts
// from, and the read, the change and the write are one transaction, so two
// devices saving at once cannot lose an update.
func upsertRecord( store *db.Store , bucket string , key []byte , newItem func() any , mutate func( item any ) error ) ( err error ) {
	err = store.Write( func( tx *db.Tx ) ( tx_err error ) {
		item := newItem()
		if tx_err = tx.Get( bucket , key , item ); tx_err != nil {
			if errors.Is( tx_err , db.ErrNotFound ) == false { return }
			item = newItem()
			tx_err = nil
		}
		if tx_err = mutate( item ); tx_err != nil { return }
		tx_err = tx.Put( bucket , key , item )
		return
	} )
	return
}

// deleteGameDataTx removes everything the game keeps for a player, as part of
// deleting the account (DeleteUser). A record that is not there is fine.
func deleteGameDataTx( tx *db.Tx , user_id uint64 ) ( err error ) {
	key := encryption.Uint64ToBytes( user_id )
	for _ , bucket := range []string{ db.BucketGames , db.BucketResults , db.BucketGameSettings , db.BucketRandom , db.BucketPlayerFeatures } {
		if err = tx.Delete( bucket , key ); err != nil { return }
	}
	return
}
