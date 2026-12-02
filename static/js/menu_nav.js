// The game's buttons outside the board: the old header's actions, which sit
// in the navbar on a wide screen and in the sidebar's Game group on a phone.
//
// The navbar group (#game-actions-wrap) shows only while the game is the
// screen showing. The sidebar's links work from any screen: they open the
// game first, then do what they say.
const MenuNav = {
  wired: false,

  init() {
    if ( this.wired ) return;
    this.wired = true;
    Dom.all( "#sidebar-game [data-action]" ).forEach( ( link ) => {
      link.addEventListener( "click" , ( event ) => {
        event.preventDefault();
        Nav.closeSidebar();
        if ( Play.active() === false ) Nav.go( "/" );
        if ( Play.ready ) Play.action( link.getAttribute( "data-action" ) );
      } );
    } );
    window.addEventListener( "nav" , ( event ) => this.onScreen( event.detail.screen ) );
  },

  onScreen( screen ) {
    const playing = screen === "play";
    Dom.show( Dom.get( "game-actions-wrap" ) , playing && Play.ready === true );
    if ( playing === false ) Menu.closeMore();
  },
};
