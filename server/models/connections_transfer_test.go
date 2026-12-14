package models

import (
	bytes "bytes"
	testing "testing"

	db "connections/server/db"
)

// A player's games move to another instance: the source exports them, the
// target imports them as a copy would (its own newer board and its own result
// stand), and deleting the source as moved removes what it carried.
func TestAPlayersGamesMoveToAnotherInstance( t *testing.T ) {
	source , target := testStore( t ) , testStore( t )
	CreateUser( source , "Owner" , RoleAdmin )
	CreateUser( target , "Owner" , RoleAdmin )
	alice , _ := CreateUser( source , "Alice" , RoleUser )
	arrival , _ := CreateUser( target , "Alice" , RoleUser )

	SaveGame( source , alice.ID , &SavedGame{ ID: "2026-01-01" , UpdatedAt: 100 , State: savedState( "2026-01-01" ) } , true )
	SaveGame( source , alice.ID , &SavedGame{ ID: "2026-01-02" , UpdatedAt: 100 , State: savedState( "2026-01-02" ) } , false )
	AddResults( source , alice.ID , []Result{ solvedResult( "2026-01-01" ) , solvedResult( "2026-01-02" ) } )
	MergeRandomDeck( source , alice.ID , &RandomDeck{ Cycle: 2 , Seen: []string{ "2025-05-05" } } )
	SaveSettings( source , alice.ID , map[ string ]any{ "show_timer": true } )
	hints := 2
	off := false
	SetPlayerFeatures( source , 0 , alice.ID , FeatureChange{ Hints: &off , MissingHint: &hints } )

	// The target's account already has a newer copy of one board and a
	// result for the other, which stay as they are.
	SaveGame( target , arrival.ID , &SavedGame{ ID: "2026-01-02" , UpdatedAt: 500 , State: savedState( "2026-01-02" ) } , true )
	AddResults( target , arrival.ID , []Result{ solvedResult( "2026-01-02" ) } )

	bundle := &bytes.Buffer{}
	if err := ExportUserData( source , alice.ID , 0 , bundle , func( manifest *TransferManifest ) {} ); err != nil { t.Fatal( err ) }
	report , err := ImportUserData( target , arrival.ID , 0 , bytes.NewReader( bundle.Bytes() ) , TransferImportOptions{} )
	if err != nil { t.Fatal( err ) }
	counts := map[ string ]ImportedPart{}
	for _ , part := range report.Parts { counts[ part.Name ] = part }
	if counts[ "saved_games" ].Imported != 1 || counts[ "saved_games" ].Skipped != 1 { t.Fatalf( "saved_games %+v" , counts[ "saved_games" ] ) }
	if counts[ "results" ].Imported != 1 || counts[ "results" ].Skipped != 1 { t.Fatalf( "results %+v" , counts[ "results" ] ) }
	if counts[ "random_deck" ].Imported != 1 || counts[ "game_settings" ].Imported != 1 || counts[ "game_features" ].Imported != 1 {
		t.Fatalf( "parts %+v" , counts )
	}
	for _ , part := range report.NotTransferred {
		if part.Name != "puzzles" { t.Fatalf( "%s not transferred: %s" , part.Name , part.Reason ) }
	}

	games , _ := GetSavedGames( target , arrival.ID )
	if len( games.Games ) != 2 || games.Games[ "2026-01-02" ].UpdatedAt != 500 || games.CurrentID != "2026-01-02" {
		t.Fatalf( "target games %+v" , games )
	}
	results , _ := GetResults( target , arrival.ID )
	if len( results ) != 2 { t.Fatalf( "target results %d" , len( results ) ) }
	deck , _ := GetRandomDeck( target , arrival.ID )
	if deck.Cycle != 2 || len( deck.Seen ) != 1 { t.Fatalf( "target deck %+v" , deck ) }
	settings , _ := GetSettings( target , arrival.ID )
	if settings == nil || settings.Values[ "show_timer" ] != true { t.Fatalf( "target settings %+v" , settings ) }
	features , _ := GetPlayerFeatures( target , arrival.ID )
	if features.HintsOff == false || features.MissingHint == nil || *features.MissingHint != 2 { t.Fatalf( "target features %+v" , features ) }

	// An account with no games takes the current board too.
	empty , _ := CreateUser( target , "Empty" , RoleUser )
	if _ , err = ImportUserData( target , empty.ID , 0 , bytes.NewReader( bundle.Bytes() ) , TransferImportOptions{} ); err != nil { t.Fatal( err ) }
	games , _ = GetSavedGames( target , empty.ID )
	if len( games.Games ) != 2 || games.CurrentID != "2026-01-01" { t.Fatalf( "empty account's games %+v" , games ) }

	// The account that moved away is deleted as moved: its records go.
	if _ , err = DeleteMovedUser( source , alice.ID , 0 ); err != nil { t.Fatal( err ) }
	if gone , _ := GetSavedGames( source , alice.ID ); len( gone.Games ) != 0 { t.Fatal( "saved games left at the source" ) }
	if results , _ = GetResults( source , alice.ID ); len( results ) != 0 { t.Fatal( "results left at the source" ) }
	if settings , _ = GetSettings( source , alice.ID ); settings != nil { t.Fatal( "settings left at the source" ) }
}

// Leaving without the delete rule must not lose anything: Left on its own
// removes only the player's own records.
func TestLeftRemovesOnlyThePlayersOwnGames( t *testing.T ) {
	store := testStore( t )
	CreateUser( store , "Owner" , RoleAdmin )
	alice , _ := CreateUser( store , "Alice" , RoleUser )
	bob , _ := CreateUser( store , "Bob" , RoleUser )
	for _ , user := range []*User{ alice , bob } {
		SaveGame( store , user.ID , &SavedGame{ ID: "2026-01-01" , UpdatedAt: 100 , State: savedState( "2026-01-01" ) } , true )
		AddResults( store , user.ID , []Result{ solvedResult( "2026-01-01" ) } )
	}
	err := store.Write( func( tx *db.Tx ) error {
		for _ , name := range []string{ "saved_games" , "results" , "random_deck" , "game_settings" , "game_features" } {
			if err := registeredPart( name ).Left( tx , alice ); err != nil { return err }
		}
		return nil
	} )
	if err != nil { t.Fatal( err ) }
	if results , _ := GetResults( store , alice.ID ); len( results ) != 0 { t.Fatal( "alice's results stayed" ) }
	if results , _ := GetResults( store , bob.ID ); len( results ) != 1 { t.Fatal( "bob's results went" ) }
	if games , _ := GetSavedGames( store , bob.ID ); len( games.Games ) != 1 { t.Fatal( "bob's games went" ) }
}
