// Sorts a category's name into a broad theme, for the Categories screen.
// It reads the name alone, so it is a guess: the first rule that matches
// wins, and anything no rule claims is "meaning" (synonyms and sets).
//
// Kept apart from categories.js so it can be run under node to check how
// the real library spreads across the themes.
const CategoryThemes = {
  // In the order the screen lists them.
  order: [ "blank" , "wordplay" , "culture" , "things" , "kinds" , "meaning" ],

  rules: [
    // ___ BALL, FIRE ___, WORDS BEFORE "BELL", ___WORM
    [ "blank" , /_{2,}|…|\.\.\.|^WORDS? (BEFORE|AFTER|FOLLOWING|PRECEDING)\b|\b(PRECEDES?|FOLLOWS?) ["“”']|\b(BEFORE|AFTER|FOLLOWING|PRECEDING) ["“”']/ ],
    // Sound, spelling and letters rather than meaning.
    [ "wordplay" , /HOMOPHONE|ANAGRAM|HIDDEN|PALINDROM|RHYME|SOUNDS? LIKE|SOUNDING|^STARTING|^STARTS? WITH|^BEGINNING|^BEGINS? WITH|^ENDING|^ENDS? (IN|WITH)|\bPLUS\b|\bMINUS\b|\+|\bLETTERS?\b|SPELLED|SPELLING|BACKWARDS?|REVERSED|\bREVERSE\b|ABBREVIAT|ACRONYM|INITIALS|SYLLABLE|VOWEL|CONSONANT|\bPREFIX|\bSUFFIX|COMPOUND WORD|WORDS? (IN|WITHIN|CONTAINING)|CONTAINING|\bPUNS?\b|ROMAN NUMERAL|WHAT ["“”'].*["“”'] MIGHT STAND FOR|\bCHANGE ONE\b/ ],
    // PARTS OF A BOOK is a part, not a book.
    [ "things" , /^THINGS?\b|^(FEATURES|PARTS|COMPONENTS|ELEMENTS|PIECES|TOOLS|EQUIPMENT|ITEMS|ACCESSORIES|INGREDIENTS|STAGES|PHASES|STEPS|SIGNS|UNITS|PLACES) (OF|IN|ON|AT|FOR)\b/ ],
    // Named people, works and brands.
    [ "culture" , /\b(SONGS?|FILMS?|MOVIES?|TV|SHOWS|SITCOMS?|SERIES|CHARACTERS?|MASCOTS?|BANDS?|SINGERS?|RAPPERS?|ARTISTS?|ALBUMS?|BRANDS?|COMPANIES|LOGOS?|CELEBRIT|FAMOUS|ACTORS?|ACTRESS|DIRECTORS?|AUTHORS?|NOVELS?|BOOKS?|POETS?|PLAYS|MUSICALS|BROADWAY|DISNEY|PIXAR|MARVEL|STAR WARS|STAR TREK|HARRY POTTER|SIMPSONS|BEATLES|SHAKESPEARE|MUPPETS?|SUPERHERO|VILLAINS?|NICKNAMES?|FIRST NAMES|LAST NAMES|NAMES|TEAMS|PLAYERS|LEGENDS?|PRESIDENTS?|KINGS?|QUEENS?|GODS?|GODDESS|MYTHOLOG|VIDEO GAMES?|BOARD GAMES?|TOYS?|CARTOONS?|COMICS?|SPORTS|NFL|NBA|MLB|NHL|OLYMPIC|ICONIC|FICTIONAL)\b/ ],
    // Things in, on or with something: SEEN IN A LAUNDRY ROOM.
    [ "things" , /^THINGS?\b|^(SEEN|FOUND|USED|HEARD|WORN|KEPT|SOLD|SAID|EATEN) |^(FEATURES|PARTS|COMPONENTS|ELEMENTS|MEMBERS|PIECES|TOOLS|EQUIPMENT|ITEMS|ACCESSORIES|INGREDIENTS|STAGES|PHASES|STEPS|SIGNS|SYMBOLS|UNITS|PLACES|ITEMS) (OF|IN|ON|AT|FOR)\b|\b(IN|ON|AT) (A|AN|THE) |\bTHAT\b|\bWITH\b|^WHAT\b|^WAYS TO\b/ ],
    // KINDS OF BEANS, CARD GAMES, CONDIMENTS: a set of the same sort.
    [ "kinds" , /^(KINDS?|TYPES?|SORTS?|VARIETIES|CLASSES|STYLES|BREEDS|CUTS|SHAPES|FORMS|CATEGORIES|GENRES|SUBGENRES|BRANDS|EXAMPLES|DIFFERENT) OF\b|^[A-Z.'’ -]*[A-Z]S$/ ],
  ],

  // "blank" | "wordplay" | "culture" | "things" | "kinds" | "meaning"
  of( name ) {
    const upper = String( name ).toUpperCase().trim();
    for ( const [ theme , pattern ] of this.rules ) {
      if ( pattern.test( upper ) ) return theme;
    }
    return "meaning";
  },

  // The form two spellings of one category share, so "WORDS BEFORE “BED”"
  // and 'WORDS BEFORE "BED"' count as one when they repeat.
  key( name ) {
    return String( name ).toUpperCase()
      .replace( /[“”″]/g , '"' ).replace( /[‘’′]/g , "'" )
      .replace( /_+/g , "___" ).replace( /\s+/g , " " ).trim();
  },
};

if ( typeof module !== "undefined" ) module.exports = CategoryThemes;
