// The game's part of the Users screen: each player's game features (hints,
// the "N missing" alert, whether they may switch on Unlimited guessing) in
// their row, and a Game history card listing every puzzle they finished.
//
// A switched-off feature is not drawn at all on the player's game; they see
// the change on their next page load.
const GameAdmin = {
  init( me ) {
    Dom.get( "user-history-close" ).addEventListener( "click" , () => this.closeHistory() );
  },

  async save( user , change ) {
    try {
      await Api.setGameFeatures( user.id , change );
      await App.refreshUsers();
    } catch ( error ) {
      App.showError( error.message );
    }
  },

  // The Game column: two toggles and the alert level, as one small group.
  featuresCell( user ) {
    const features = user.features || {};
    const toggle = ( name , labelKey ) => {
      const on = name === "unlimited_guesses" ? features[ name ] === true : features[ name ] !== false;
      return Dom.el( "button" , {
        class: "btn btn-sm " + ( on ? "btn-outline-primary" : "btn-outline-secondary" ),
        text: I18n.format( labelKey , { state: I18n.get( on ? "game_admin.feature_on" : "game_admin.feature_off" ) } ),
        attrs: {
          type: "button",
          "aria-pressed": on ? "true" : "false",
          title: I18n.get( on ? "game_admin.feature_turn_off" : "game_admin.feature_turn_on" ),
          "data-write": "",
        },
        on: { click: () => {
          const change = {};
          change[ name ] = !on;
          this.save( user , change );
        } },
      } );
    };

    const level = Number.isInteger( features.missing_hint ) ? features.missing_hint : 1;
    const select = Dom.el( "select" , {
      class: "form-select form-select-sm w-auto",
      attrs: { "aria-label": I18n.get( "game_admin.feature_missing" ) , "data-write": "" },
      children: [ 0 , 1 , 2 , 3 ].map( ( value ) => {
        const option = Dom.el( "option" , {
          text: value === 0 ? I18n.get( "game_admin.feature_missing_off" ) : I18n.format( "game_admin.feature_missing_level" , { count: value } ),
          attrs: { value: String( value ) },
        } );
        option.selected = value === level;
        return option;
      } ),
      on: { change: ( event ) => this.save( user , { missing_hint: Number( event.target.value ) } ) },
    } );

    return Dom.el( "div" , { class: "d-flex flex-wrap align-items-center gap-1" , children: [
      toggle( "hints" , "game_admin.feature_hints" ),
      toggle( "unlimited_guesses" , "game_admin.feature_unlimited" ),
      Dom.el( "label" , { class: "d-inline-flex align-items-center gap-1 small text-nowrap" , children: [
        Dom.el( "span" , { text: I18n.get( "game_admin.feature_missing" ) } ),
        select,
      ] } ),
    ] } );
  },

  historyButton( user ) {
    return Dom.el( "button" , {
      class: "btn btn-sm btn-outline-secondary",
      text: I18n.get( "game_admin.history_button" ),
      attrs: { type: "button" },
      on: { click: () => this.openHistory( user ) },
    } );
  },

  // Built whole before it goes in, so nothing moves while it loads.
  async openHistory( user ) {
    let data;
    try {
      data = await Api.userResults( user.id );
    } catch ( error ) {
      App.showError( error.message || I18n.get( "history.load_failed" ) );
      return;
    }
    const results = ( data.results || [] ).slice().sort( ( a , b ) => b.finished_at - a.finished_at );
    const wins = results.filter( ( result ) => result.outcome === "solved" );
    Dom.text( Dom.get( "user-history-heading" ) , I18n.get( "game_admin.history_heading" ) + " · " + data.user.display_name );
    Dom.text( Dom.get( "user-history-totals" ) , I18n.format( "history.totals" , {
      games: results.length,
      wins: wins.length,
      perfect: wins.filter( ( result ) => result.mistakes === 0 ).length,
    } ) );

    const cell = ( text , className ) => Dom.el( "td" , { text: text , class: className || "" } );
    const rows = results.map( ( result ) => {
      const minutes = Math.floor( result.seconds / 60 );
      return Dom.el( "tr" , { children: [
        cell( I18n.format( "history.puzzle_label" , { id: result.puzzle_id , date: result.game_id } ) , "text-nowrap" ),
        cell( new Date( result.finished_at ).toLocaleString() , "text-nowrap" ),
        cell( I18n.get( "history.kind_" + result.kind ) ),
        cell( I18n.get( "history.outcome_" + result.outcome + ( result.unlimited ? "_unlimited" : "" ) ) , "outcome-" + result.outcome ),
        cell( String( result.mistakes ) ),
        cell( String( result.hints ) ),
        cell( minutes + ":" + String( result.seconds % 60 ).padStart( 2 , "0" ) , "text-nowrap" ),
        cell( String( Score.skill( result ).total ) ),
        Dom.el( "td" , { children: [ Score.gridElement( result , true ) ] } ),
      ] } );
    } );
    const body = Dom.el( "tbody" , { children: rows } );
    const table = Dom.get( "user-history-table" );
    table.replaceChild( body , table.querySelector( "tbody" ) );
    Dom.show( Dom.get( "user-history-empty" ) , results.length === 0 );
    const card = Dom.get( "user-history" );
    Dom.show( card , true );
    Dom.reveal( card , "start" );
  },

  closeHistory() {
    Dom.show( Dom.get( "user-history" ) , false );
  },
};
