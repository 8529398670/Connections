package models

import (
	json "encoding/json"
	testing "testing"
	time "time"
)

func savedState( id string ) ( state json.RawMessage ) {
	state = json.RawMessage( `{"id":"` + id + `"}` )
	return
}

func solvedResult( date string ) ( result Result ) {
	result = Result{
		GameID: date , PuzzleID: 1 , Kind: "calendar" , Outcome: "solved" ,
		Guesses: [][]int{ { 0 , 1 , 2 , 3 } , { 4 , 5 , 6 , 7 } , { 8 , 9 , 10 , 11 } , { 12 , 13 , 14 , 15 } } ,
		FinishedAt: time.Now().UnixMilli(),
	}
	return
}

// Copying a player gives the target their boards, results and deck, keeps
// what the target already has of its own, and leaves the puzzle library out.
func TestCopyingAPlayersGames( t *testing.T ) {
	store := testStore( t )
	CreateUser( store , "Owner" , RoleAdmin )
	alice , _ := CreateUser( store , "Alice" , RoleUser )
	bob , _ := CreateUser( store , "Bob" , RoleUser )

	SaveGame( store , alice.ID , &SavedGame{ ID: "2026-01-01" , UpdatedAt: 100 , State: savedState( "2026-01-01" ) } , true )
	SaveGame( store , alice.ID , &SavedGame{ ID: "2026-01-02" , UpdatedAt: 100 , State: savedState( "2026-01-02" ) } , false )
	SaveGame( store , bob.ID , &SavedGame{ ID: "2026-01-02" , UpdatedAt: 500 , State: savedState( "2026-01-02" ) } , false )
	AddResults( store , alice.ID , []Result{ solvedResult( "2026-01-01" ) , solvedResult( "2026-01-02" ) } )
	AddResults( store , bob.ID , []Result{ solvedResult( "2026-01-02" ) } )
	MergeRandomDeck( store , alice.ID , &RandomDeck{ Cycle: 0 , Seen: []string{ "2025-05-05" } } )
	SaveSettings( store , alice.ID , map[ string ]any{ "show_timer": true } )

	report , err := CopyUserData( store , bob.ID , alice.ID , 0 , CopyOptions{ OnNameClash: ClashSuffix } )
	if err != nil { t.Fatal( err ) }
	counts := map[ string ]PartReport{}
	for _ , part := range report.Parts { counts[ part.Name ] = part }
	if counts[ "saved_games" ].Copied != 1 || counts[ "saved_games" ].Skipped != 1 { t.Fatalf( "saved_games %+v" , counts[ "saved_games" ] ) }
	if counts[ "results" ].Copied != 1 || counts[ "results" ].Skipped != 1 { t.Fatalf( "results %+v" , counts[ "results" ] ) }
	if counts[ "random_deck" ].Copied != 1 { t.Fatalf( "random_deck %+v" , counts[ "random_deck" ] ) }
	if counts[ "game_settings" ].Copied != 1 { t.Fatalf( "game_settings %+v" , counts[ "game_settings" ] ) }
	left := false
	for _ , part := range report.NotCopied { left = left || part.Name == "puzzles" }
	if left == false { t.Fatal( "puzzles not listed as not copied" ) }

	games , _ := GetSavedGames( store , bob.ID )
	if len( games.Games ) != 2 || games.Games[ "2026-01-02" ].UpdatedAt != 500 || games.CurrentID != "2026-01-01" {
		t.Fatalf( "bob's games %+v" , games )
	}
	results , _ := GetResults( store , bob.ID )
	if len( results ) != 2 { t.Fatalf( "bob's results %d" , len( results ) ) }
	deck , _ := GetRandomDeck( store , bob.ID )
	if len( deck.Seen ) != 1 { t.Fatalf( "bob's deck %+v" , deck ) }
}

// A two-way mirror carries new boards and results both ways, and the later
// move on a board both changed.
func TestMirroringAPlayersGames( t *testing.T ) {
	store := testStore( t )
	CreateUser( store , "Owner" , RoleAdmin )
	alice , _ := CreateUser( store , "Alice" , RoleUser )
	bob , _ := CreateUser( store , "Bob" , RoleUser )

	SaveGame( store , alice.ID , &SavedGame{ ID: "2026-01-01" , UpdatedAt: 100 , State: savedState( "2026-01-01" ) } , true )
	AddResults( store , alice.ID , []Result{ solvedResult( "2026-01-01" ) } )
	mirror , err := CreateMirror( store , alice.ID , bob.ID , true , ClashSuffix , 0 )
	if err != nil { t.Fatal( err ) }

	games , _ := GetSavedGames( store , bob.ID )
	if games.Games[ "2026-01-01" ] == nil { t.Fatal( "board not mirrored to bob" ) }
	results , _ := GetResults( store , bob.ID )
	if len( results ) != 1 { t.Fatal( "result not mirrored to bob" ) }

	// Bob plays on and starts another board; both reach Alice.
	SaveGame( store , bob.ID , &SavedGame{ ID: "2026-01-01" , UpdatedAt: 900 , State: savedState( "2026-01-01" ) } , true )
	SaveGame( store , bob.ID , &SavedGame{ ID: "2026-01-03" , UpdatedAt: 50 , State: savedState( "2026-01-03" ) } , false )
	MergeRandomDeck( store , bob.ID , &RandomDeck{ Cycle: 0 , Seen: []string{ "2025-05-05" } } )
	if _ , err = SyncMirror( store , mirror.ID ); err != nil { t.Fatal( err ) }
	games , _ = GetSavedGames( store , alice.ID )
	if games.Games[ "2026-01-01" ].UpdatedAt != 900 || games.Games[ "2026-01-03" ] == nil { t.Fatalf( "alice's games %+v" , games.Games ) }
	deck , _ := GetRandomDeck( store , alice.ID )
	if len( deck.Seen ) != 1 { t.Fatalf( "alice's deck %+v" , deck ) }

	// Nothing changed: a second sync writes nothing.
	again , err := SyncMirror( store , mirror.ID )
	if err != nil { t.Fatal( err ) }
	for _ , part := range again.LastReport {
		if part.Copied + part.Updated + part.Deleted != 0 { t.Fatalf( "idle sync changed %+v" , part ) }
	}
}
