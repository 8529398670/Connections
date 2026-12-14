// The Categories screen: every group from every board, in one list a player
// can search, sort and narrow by theme (category_themes.js) and colour.
//
// A category is one name: when the same name comes back on another day it is
// one row listing each day it was used. Boards the player has not finished are
// left out unless they switch spoilers on, so the screen never gives away a
// puzzle they have still to play. The list is fetched the first time the
// screen opens (GET /api/categories), not at start-up.
//
// Play.init calls Categories.init() once the player's saved data is loaded.
const Categories = {
  PAGE: 150,
  SPOILER_KEY: "connections.categories.spoilers",
  rows: null,         // [ row ], built once from the server's list
  loading: null,      // the fetch under way
  theme: "all",
  levels: [ true , true , true , true ],
  shown: 0,           // rows drawn so far of the current filtered list
  filtered: [],

  init() {
    this.spoilers = this.readSpoilers();
    Dom.get( "categories-spoilers" ).checked = this.spoilers;
    Dom.get( "categories-spoilers" ).addEventListener( "change" , ( event ) => {
      this.spoilers = event.target.checked;
      try { window.localStorage.setItem( this.SPOILER_KEY , this.spoilers ? "1" : "0" ); } catch ( error ) { /* storage blocked */ }
      this.render();
    } );
    Dom.get( "categories-sort" ).addEventListener( "change" , () => this.render() );
    Dom.typed( Dom.get( "categories-search" ) , () => this.render() , 150 );
    Dom.get( "categories-more" ).addEventListener( "click" , () => this.drawMore() );
    window.addEventListener( "nav" , ( event ) => {
      if ( event.detail.screen === "categories" ) this.open();
    } );
  },

  readSpoilers() {
    try { return window.localStorage.getItem( this.SPOILER_KEY ) === "1"; } catch ( error ) { return false; }
  },

  async open() {
    if ( this.rows === null ) {
      if ( this.loading === null ) this.loading = this.load();
      await this.loading;
    }
    if ( this.rows !== null ) this.render();
  },

  async load() {
    Dom.show( Dom.get( "categories-loading" ) , true );
    try {
      const reply = await Api.categories();
      this.rows = this.build( reply.puzzles || [] );
    } catch ( error ) {
      this.loading = null;
      App.showError( I18n.get( "categories.load_failed" ) );
    }
    Dom.show( Dom.get( "categories-loading" ) , false );
  },

  // One row per category name, its days newest first.
  build( puzzles ) {
    const byKey = {};
    const rows = [];
    puzzles.forEach( function ( puzzle ) {
      ( puzzle.groups || [] ).forEach( function ( group ) {
        const key = CategoryThemes.key( group.group );
        let row = byKey[ key ];
        if ( !row ) {
          row = { key: key , name: group.group , theme: CategoryThemes.of( group.group ) , uses: [] };
          byKey[ key ] = row;
          rows.push( row );
        }
        row.uses.push( {
          date: puzzle.date,
          id: puzzle.id,
          level: group.level,
          members: group.members || [],
          search: ( group.group + " " + ( group.members || [] ).join( " " ) ).toUpperCase(),
        } );
      } );
    } );
    rows.forEach( function ( row ) {
      row.uses.sort( function ( a , b ) { return a.date < b.date ? 1 : -1; } );
    } );
    return rows;
  },

  // The days a player has finished, win or lose: the only boards whose
  // answers are no longer a surprise.
  finished() {
    const done = {};
    SyncStore.results.forEach( function ( result ) { done[ result.game_id ] = true; } );
    Puzzles.dates.forEach( function ( date ) {
      if ( done[ date ] ) return;
      const saved = SyncStore.game( date );
      if ( saved && ( saved.status === "solved" || saved.status === "failed" ) ) done[ date ] = true;
    } );
    return done;
  },

  // The rows left once spoilers, the search and the colours have had their
  // say, each cut down to the days that passed. theme is applied separately,
  // so the chips can count every theme.
  visible() {
    const today = Dates.today();
    const done = this.spoilers ? null : this.finished();
    const words = Dom.get( "categories-search" ).value.trim().toUpperCase().split( /\s+/ ).filter( Boolean );
    const levels = this.levels;
    let hidden = 0;
    const out = [];
    this.rows.forEach( function ( row ) {
      const uses = row.uses.filter( function ( use ) {
        if ( use.date > today ) return false;
        if ( done && !done[ use.date ] ) { hidden += 1; return false; }
        if ( levels[ use.level ] === false ) return false;
        return words.every( function ( word ) { return use.search.indexOf( word ) !== -1; } );
      } );
      if ( uses.length > 0 ) out.push( { row: row , uses: uses } );
    } );
    return { list: out , hidden: hidden };
  },

  sorters: {
    newest( a , b ) { return a.uses[ 0 ].date < b.uses[ 0 ].date ? 1 : a.uses[ 0 ].date > b.uses[ 0 ].date ? -1 : 0; },
    oldest( a , b ) {
      const first = function ( item ) { return item.uses[ item.uses.length - 1 ].date; };
      return first( a ) < first( b ) ? -1 : first( a ) > first( b ) ? 1 : 0;
    },
    az( a , b ) { return a.row.key.localeCompare( b.row.key ); },
    level( a , b ) { return ( a.uses[ 0 ].level - b.uses[ 0 ].level ) || Categories.sorters.newest( a , b ); },
    repeats( a , b ) { return ( b.uses.length - a.uses.length ) || Categories.sorters.az( a , b ); },
    theme( a , b ) {
      const order = CategoryThemes.order;
      return ( order.indexOf( a.row.theme ) - order.indexOf( b.row.theme ) ) || Categories.sorters.az( a , b );
    },
  },

  render() {
    if ( this.rows === null ) return;
    const found = this.visible();
    this.renderThemes( found.list );
    this.renderLevels();
    const theme = this.theme;
    const sort = Dom.get( "categories-sort" ).value;
    this.filtered = found.list.filter( function ( item ) { return theme === "all" || item.row.theme === theme; } );
    this.filtered.sort( this.sorters[ sort ] || this.sorters.newest );
    this.sort = sort;

    Dom.text( Dom.get( "categories-count" ) , I18n.format( "categories.count" , { count: this.filtered.length.toLocaleString() } ) );
    const spoilerNote = Dom.get( "categories-hidden" );
    Dom.text( spoilerNote , I18n.format( "categories.hidden" , { count: found.hidden.toLocaleString() } ) );
    Dom.show( spoilerNote , found.hidden > 0 );
    const finishedNone = !this.spoilers && found.list.length === 0 && found.hidden > 0;
    Dom.show( Dom.get( "categories-empty" ) , this.filtered.length === 0 );
    Dom.text( Dom.get( "categories-empty" ) , I18n.get( finishedNone ? "categories.empty_unplayed" : "categories.empty" ) );

    Dom.clear( Dom.get( "categories-list" ) );
    this.shown = 0;
    this.lastTheme = null;
    this.drawMore();
  },

  // "All" and one chip per theme, each with how many rows it would show.
  renderThemes( list ) {
    const counts = { all: list.length };
    list.forEach( function ( item ) { counts[ item.row.theme ] = ( counts[ item.row.theme ] || 0 ) + 1; } );
    const holder = Dom.get( "categories-themes" );
    Dom.clear( holder );
    [ "all" ].concat( CategoryThemes.order ).forEach( ( theme ) => {
      const active = this.theme === theme;
      holder.appendChild( Dom.el( "button" , {
        class: "cat-chip" + ( active ? " active" : "" ),
        attrs: { type: "button" , "aria-pressed": String( active ) , "data-scroll": "free" },
        children: [
          Dom.el( "span" , { text: I18n.get( "categories.theme_" + theme ) } ),
          Dom.el( "span" , { class: "cat-chip-count" , text: ( counts[ theme ] || 0 ).toLocaleString() } ),
        ],
        on: { click: () => { this.theme = theme; this.render(); } },
      } ) );
    } );
    const note = Dom.get( "categories-theme-note" );
    Dom.text( note , this.theme === "all" ? "" : I18n.get( "categories.about_" + this.theme ) );
    Dom.show( note , this.theme !== "all" );
  },

  renderLevels() {
    const holder = Dom.get( "categories-levels" );
    Dom.clear( holder );
    this.levels.forEach( ( on , level ) => {
      holder.appendChild( Dom.el( "button" , {
        class: "cat-level level-" + level + ( on ? "" : " off" ),
        attrs: {
          type: "button",
          "aria-pressed": String( on ),
          "aria-label": I18n.get( "categories.level_" + level ),
          title: I18n.get( "categories.level_" + level ),
          "data-scroll": "free",
        },
        on: { click: () => {
          this.levels[ level ] = !this.levels[ level ];
          // Switching off the last colour would show nothing: show them all.
          if ( this.levels.every( function ( each ) { return each === false; } ) ) this.levels = [ true , true , true , true ];
          this.render();
        } },
      } ) );
    } );
  },

  drawMore() {
    const list = Dom.get( "categories-list" );
    const end = Math.min( this.shown + this.PAGE , this.filtered.length );
    for ( let index = this.shown; index < end; index += 1 ) {
      const item = this.filtered[ index ];
      if ( this.sort === "theme" && item.row.theme !== this.lastTheme ) {
        this.lastTheme = item.row.theme;
        list.appendChild( Dom.el( "li" , {
          class: "cat-heading",
          children: [ Dom.el( "h3" , { text: I18n.get( "categories.theme_" + item.row.theme ) } ) ],
        } ) );
      }
      list.appendChild( this.rowFor( item ) );
    }
    this.shown = end;
    const more = Dom.get( "categories-more" );
    Dom.text( more , I18n.format( "categories.more" , { count: ( this.filtered.length - end ).toLocaleString() } ) );
    Dom.show( more , end < this.filtered.length );
  },

  rowFor( item ) {
    const row = item.row;
    const head = [ Dom.el( "span" , { class: "cat-name level-" + item.uses[ 0 ].level , text: row.name } ) ];
    if ( item.uses.length > 1 ) {
      head.push( Dom.el( "span" , {
        class: "cat-repeat",
        text: I18n.format( "categories.repeat" , { count: item.uses.length } ),
      } ) );
    }
    if ( this.theme === "all" && this.sort !== "theme" ) {
      head.push( Dom.el( "span" , { class: "cat-theme" , text: I18n.get( "categories.theme_" + row.theme ) } ) );
    }
    const uses = item.uses.map( function ( use ) {
      return Dom.el( "li" , {
        class: "cat-use",
        children: [
          Dom.el( "span" , { class: "cat-dot level-" + use.level , attrs: { "aria-hidden": "true" } } ),
          Dom.el( "span" , { class: "cat-words" , text: use.members.join( " · " ) } ),
          Dom.el( "a" , {
            class: "cat-day",
            text: I18n.format( "categories.day" , { date: Dates.display( use.date , "medium" ) , id: use.id } ),
            attrs: { href: Links.pathFor( use.date ) , title: I18n.get( "categories.open_board" ) },
            on: { click: function ( event ) {
              if ( event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0 ) return;
              event.preventDefault();
              Categories.openBoard( use.date );
            } },
          } ),
        ],
      } );
    } );
    return Dom.el( "li" , {
      class: "cat-row",
      children: [
        Dom.el( "div" , { class: "cat-head" , children: head } ),
        Dom.el( "ul" , { class: "cat-uses" , children: uses } ),
      ],
    } );
  },

  // Over to the game, on that day's board.
  openBoard( date ) {
    Nav.go( Links.pathFor( date ) );
    Play.open( date , "calendar" , "replace" );
  },
};
