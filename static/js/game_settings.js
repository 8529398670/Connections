// The settings dialog. The list is built from NAMES, and each label comes
// from settings.<name> in language.yaml -- so emptying a label there removes
// that setting from the dialog, like every other piece of text in the app.
//
// The names must match the allow-list in server/models/connections_settings.go;
// the server refuses any it does not know. Every setting is a switch.
const GameSettings = {
  // unlimited_guessing is only drawn for a player an admin has allowed it;
  // play.js hides it otherwise.
  GAMEBOARD: [ "show_timer" , "sound_on_solve" , "unlimited_guessing" ],
  APPEARANCE: [ "dark_mode" ],

  // The defaults: no clock on screen, a chime on a win, light mode
  // unless someone opts in.
  DEFAULTS: {
    show_timer: false,
    sound_on_solve: true,
    dark_mode: false,
    unlimited_guessing: false,
  },

  values: {},
  onChange: null,
  inputs: {},

  init( saved , onChange ) {
    this.onChange = onChange;
    this.values = Object.assign( {} , this.DEFAULTS );
    const stored = saved && saved.values ? saved.values : {};
    Object.keys( this.DEFAULTS ).forEach( function ( name ) {
      if ( typeof stored[ name ] === "boolean" ) GameSettings.values[ name ] = stored[ name ];
    } );
    // Dark mode is the page's theme (theme.js), so the switch shows the mode
    // of the theme in use rather than a value of its own.
    this.values.dark_mode = Theme.find( Theme.current ).mode === "dark";
    this.build( Dom.get( "settings-list" ) , this.GAMEBOARD );
    this.build( Dom.get( "appearance-list" ) , this.APPEARANCE );
    Theme.onChange.push( function () {
      const dark = Theme.find( Theme.current ).mode === "dark";
      GameSettings.values.dark_mode = dark;
      if ( GameSettings.inputs.dark_mode ) GameSettings.inputs.dark_mode.checked = dark;
    } );
  },

  build( list , names ) {
    if ( !list ) return;
    names.forEach( function ( name ) {
      const label = I18n.get( "game_settings." + name );
      if ( label === "" ) return;
      const input = Dom.el( "input" , { attrs: { type: "checkbox" , id: "setting-" + name } } );
      input.checked = GameSettings.values[ name ];
      input.addEventListener( "change" , function () { GameSettings.set( name , input.checked ); } );
      GameSettings.inputs[ name ] = input;
      list.appendChild( Dom.el( "li" , { children: [
        Dom.el( "label" , { class: "setting-row" , attrs: { for: "setting-" + name } , children: [
          input,
          Dom.el( "span" , { text: label } ),
        ] } ),
      ] } ) );
    } );
  },

  // Takes a setting out of the dialog entirely, when the player cannot use
  // the feature it controls. Its saved value is kept, so it is back as it
  // was if the feature is switched on again; callers check the feature.
  hide( name ) {
    const input = this.inputs[ name ];
    if ( input && input.closest( "li" ) ) input.closest( "li" ).remove();
    delete this.inputs[ name ];
  },

  get( name ) {
    return this.values[ name ] === true;
  },

  set( name , value ) {
    if ( SyncStore.viewing ) return; // a view link changes nothing (play.js)
    this.values[ name ] = value;
    if ( this.inputs[ name ] ) this.inputs[ name ].checked = value;
    if ( name === "dark_mode" ) this.applyTheme();
    SyncStore.saveSettings( this.values );
    if ( this.onChange ) this.onChange( name );
  },

  // Signed in, the first theme on the account's list in the wanted mode is
  // picked and saved there, as the Appearance screen would. Signed out, or
  // with no such theme, the theme in use switches mode in this browser only.
  applyTheme() {
    const want = this.values.dark_mode ? "dark" : "light";
    const current = Theme.find( Theme.current );
    if ( current.mode === want ) return;
    const match = Theme.list.find( function ( theme ) { return theme.mode === want; } );
    if ( match && App.currentUser ) {
      Theme.pick( match.id ).catch( function ( error ) { App.showError( error.message ); } );
      return;
    }
    const switched = Theme.setMode( Theme.copy( current ) , want );
    Theme.apply( switched );
    Theme.keep( switched );
  },
};
