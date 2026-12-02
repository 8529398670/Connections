package models

import (
	errors "errors"

	db "connections/server/db"
	encryption "connections/server/encryption"
)

const (
	DefaultMissingHint = 1
	MaxMissingHint     = 3
)

// PlayerFeatures is what an admin has switched on or off for one player: the
// Hints button, how early the "N missing" alert shows, and whether the
// player may turn on Unlimited guessing. One record per player in
// db.BucketPlayerFeatures, kept apart from the account so the template's User
// stays as it is. A player with no record has the defaults below, and the
// zero values are the defaults, so the record only has to hold what differs.
type PlayerFeatures struct {
	// Hints switched off for this player; the game page does not draw them.
	HintsOff bool `json:"hints_off,omitempty"`
	// How many tiles a wrong guess can be from a group before the page says
	// "N missing": 0 never, 3 always. nil is DefaultMissingHint.
	MissingHint *int `json:"missing_hint,omitempty"`
	// Whether this player may switch on Unlimited guessing in their settings.
	UnlimitedGuesses bool `json:"unlimited_guesses,omitempty"`
}

// PlayerFeaturesView is the game page's view of what a player may use, the
// same three keys the page has always read. A switched-off feature is not
// greyed out there -- it is not drawn at all.
type PlayerFeaturesView struct {
	Hints            bool `json:"hints" jsonschema_description:"false when an admin switched hints off for this player."`
	MissingHint      int  `json:"missing_hint" jsonschema:"minimum=0,maximum=3" jsonschema_description:"How close a wrong guess must be to a group for the page to say N missing: 0 never, 3 always. Default 1."`
	UnlimitedGuesses bool `json:"unlimited_guesses" jsonschema_description:"Whether the player may switch on Unlimited guessing."`
}

func ( PlayerFeaturesView ) APIName() ( name string ) { name = "PlayerFeatures"; return }

func ( features *PlayerFeatures ) MissingHintLevel() ( level int ) {
	level = DefaultMissingHint
	if features.MissingHint != nil { level = *features.MissingHint }
	return
}

// View is the JSON the game page and the admin screen read.
func ( features *PlayerFeatures ) View() ( view PlayerFeaturesView ) {
	view = PlayerFeaturesView{
		Hints:            features.HintsOff == false,
		MissingHint:      features.MissingHintLevel(),
		UnlimitedGuesses: features.UnlimitedGuesses,
	}
	return
}

// FeatureChange is one admin edit to a player's features; a nil field leaves
// that feature as it is.
type FeatureChange struct {
	Hints            *bool
	MissingHint      *int
	UnlimitedGuesses *bool
}

// GetPlayerFeatures is the player's features, or the defaults for one who has
// none saved.
func GetPlayerFeatures( store *db.Store , user_id uint64 ) ( features *PlayerFeatures , err error ) {
	features = &PlayerFeatures{}
	err = store.Get( db.BucketPlayerFeatures , encryption.Uint64ToBytes( user_id ) , features )
	if errors.Is( err , db.ErrNotFound ) {
		features = &PlayerFeatures{}
		err = nil
	}
	if err != nil { features = nil }
	return
}

// SetPlayerFeatures applies one admin edit to a player's game features. It is
// held to mayActOnTx like every other write to someone else's account: only
// the owner changes an admin's, and nobody the owner's. A missing account is
// db.ErrNotFound; missing_hint outside 0 to MaxMissingHint is the caller's to
// refuse before it gets here.
func SetPlayerFeatures( store *db.Store , actor_id uint64 , user_id uint64 , change FeatureChange ) ( features *PlayerFeatures , err error ) {
	err = store.Write( func( tx *db.Tx ) ( tx_err error ) {
		key := encryption.Uint64ToBytes( user_id )
		user := &User{}
		if tx_err = tx.Get( db.BucketUsers , key , user ); tx_err != nil { return }
		if tx_err = mayActOnTx( tx , actor_id , user ); tx_err != nil { return }
		stored := &PlayerFeatures{}
		if tx_err = tx.Get( db.BucketPlayerFeatures , key , stored ); tx_err != nil {
			if errors.Is( tx_err , db.ErrNotFound ) == false { return }
			stored = &PlayerFeatures{}
			tx_err = nil
		}
		if change.Hints != nil { stored.HintsOff = *change.Hints == false }
		if change.MissingHint != nil {
			level := *change.MissingHint
			stored.MissingHint = &level
		}
		if change.UnlimitedGuesses != nil { stored.UnlimitedGuesses = *change.UnlimitedGuesses }
		if tx_err = tx.Put( db.BucketPlayerFeatures , key , stored ); tx_err != nil { return }
		features = stored
		return
	} )
	if err != nil { features = nil }
	return
}

// ListPlayerFeatures maps each player who has a record to it, in one pass,
// for the admin user list. A player not in the map has the defaults.
func ListPlayerFeatures( store *db.Store ) ( found map[uint64]*PlayerFeatures , err error ) {
	found = map[uint64]*PlayerFeatures{}
	err = store.ForEach( db.BucketPlayerFeatures , func() any { return &PlayerFeatures{} } ,
		func( key []byte , item any ) bool {
			found[ encryption.BytesToUint64( key ) ] = item.( *PlayerFeatures )
			return true
		} )
	return
}
