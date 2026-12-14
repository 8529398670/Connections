// The game's calls to the server, added onto Api (api.js) so the game's own
// files call them by the names they always had.
Object.assign( Api , {
  // The boards. Public: anyone can play signed out.
  puzzles()                    { return this.request( "/api/puzzles" ); },
  puzzle( date )               { return this.request( "/api/puzzles/" + encodeURIComponent( date ) ); },
  categories()                 { return this.request( "/api/categories" ); },

  // Storage for a signed-in player. sync.js is the only caller. A save sent
  // as the tab closes goes with keepalive, so it finishes anyway.
  gameSettings()               { return this.request( "/api/connections/settings" ); },
  saveGameSettings( values )   { return this.post( "/api/connections/settings" , { settings: values } ); },
  savedGames()                 { return this.request( "/api/connections/games" ); },
  saveGame( entry , makeCurrent , keepalive ) {
    return this.postKeepalive( "/api/connections/games" , {
      id: entry.id , updated_at: entry.updated_at , state: entry.state , make_current: makeCurrent,
    } , keepalive );
  },
  results()                    { return this.request( "/api/connections/results" ); },
  addResults( results )        { return this.post( "/api/connections/results" , { results: results } ); },
  randomDeck()                 { return this.request( "/api/connections/random" ); },
  mergeRandomDeck( deck , keepalive ) {
    return this.postKeepalive( "/api/connections/random" , { cycle: deck.cycle , seen: deck.seen } , keepalive );
  },

  postKeepalive( path , body , keepalive ) {
    return this.request( path , {
      method: "POST",
      body: Object.assign( {} , body || {} , { csrf_token: this.csrfToken } ),
      keepalive: keepalive === true,
    } );
  },

  // Admin: one player's game features and finished games.
  // change: any of { hints: bool , missing_hint: 0-3 , unlimited_guesses: bool }
  setGameFeatures( userId , change ) { return this.post( "/api/admin/users/" + userId + "/game-features" , change ); },
  userResults( userId )        { return this.request( "/api/admin/users/" + userId + "/results" ); },
  importPuzzles( body )        { return this.post( "/api/admin/puzzles/import" , body ); },
} );

// get() with {placeholders} filled in, as the game's files expect.
if ( typeof I18n.format !== "function" ) {
  I18n.format = function ( key , params ) {
    return I18n.get( key ).replace( /\{(\w+)\}/g , function ( match , name ) {
      return params && params[ name ] != null ? String( params[ name ] ) : match;
    } );
  };
}

