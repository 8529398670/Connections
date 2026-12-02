// The admin's Puzzles screen: import a JSON list of boards into the library,
// see how many it holds, and export it as a file the import takes back.
//
// The file is read here and sent in batches of up to 200 boards (the inline
// limit of POST /api/admin/puzzles/import), so a whole archive goes in a few
// ordinary requests. The counts the server answers are added up.
const PuzzlesAdmin = {
  BATCH: 200,

  async init( me ) {
    if ( me.role !== "admin" ) return;
    Dom.show( Dom.get( "puzzles-panel" ) , true );
    Dom.onSubmit( Dom.get( "puzzles-import-form" ) , this.onImport.bind( this ) );
    await this.refresh();
  },

  async refresh() {
    const index = await Api.puzzles();
    const count = ( index.puzzles || [] ).length;
    Dom.text( Dom.get( "puzzles-library" ) , count === 0
      ? I18n.get( "puzzles_admin.library_empty" )
      : I18n.format( "puzzles_admin.library_count" , { count: count , first: index.first , latest: index.latest } ) );
    const exporter = Dom.get( "puzzles-export" );
    exporter.href = Api.puzzlesExportPath();
    exporter.download = "";
    Dom.show( exporter , count > 0 );
  },

  async onImport( event ) {
    event.preventDefault();
    const file = Dom.get( "puzzles-file" ).files[ 0 ];
    if ( !file ) return;
    const button = Dom.get( "puzzles-import-button" );
    const result = Dom.get( "puzzles-import-result" );
    Dom.show( result , false );

    let entries;
    try {
      entries = JSON.parse( await file.text() );
    } catch ( error ) {
      App.showError( I18n.get( "puzzles_admin.bad_file" ) || error.message );
      return;
    }
    if ( Array.isArray( entries ) === false ) {
      App.showError( I18n.get( "puzzles_admin.bad_file" ) );
      return;
    }

    const replace = Dom.get( "puzzles-replace" ).checked;
    const total = { added: 0 , replaced: 0 , kept: 0 , dropped: 0 , library: 0 };
    const progress = Dom.get( "puzzles-import-progress" );
    const bar = Dom.get( "puzzles-import-bar" );
    button.disabled = true;
    Dom.show( progress , true );
    try {
      for ( let start = 0 ; start < entries.length ; start += this.BATCH ) {
        const reply = await Api.importPuzzles( { puzzles: entries.slice( start , start + this.BATCH ) , replace: replace } );
        [ "added" , "replaced" , "kept" , "dropped" ].forEach( ( name ) => { total[ name ] += reply[ name ] || 0; } );
        total.library = reply.library;
        bar.style.width = Math.round( Math.min( start + this.BATCH , entries.length ) / entries.length * 100 ) + "%";
      }
    } catch ( error ) {
      // Batches before this one are in: say what landed, then why it stopped.
      App.showError( error.message );
      if ( total.library === 0 && total.added === 0 && total.replaced === 0 ) {
        button.disabled = false;
        Dom.show( progress , false );
        bar.style.width = "0%";
        return;
      }
    } finally {
      button.disabled = false;
      Dom.show( progress , false );
      bar.style.width = "0%";
    }
    Dom.text( result , I18n.format( "puzzles_admin.result" , total ) );
    Dom.show( result , true );
    Dom.get( "puzzles-import-form" ).reset();
    await this.refresh();
  },
};
