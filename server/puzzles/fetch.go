package puzzles

import (
	context "context"
	errors "errors"
	fmt "fmt"
	io "io"
	http "net/http"
	url "net/url"
	strings "strings"
	time "time"
)

const fetchTimeout = 30 * time.Second

// Fetcher downloads the public archive of boards. It holds the ETag of the
// last answer, so a poll when nothing changed costs a 304 and no body. The
// ETag lives in memory only: after a restart the first poll downloads the
// archive again, and importing it again changes nothing.
type Fetcher struct {
	Client *http.Client
	etag   string
	url    string
}

func NewFetcher() ( fetcher *Fetcher ) {
	fetcher = &Fetcher{
		Client: &http.Client{
			Timeout: fetchTimeout,
			// Following a redirect must not downgrade to plain http.
			CheckRedirect: func( request *http.Request , via []*http.Request ) ( redirect_err error ) {
				if request.URL.Scheme != "https" { redirect_err = errors.New( "refusing a non-https redirect" ) }
				if len( via ) >= 5 { redirect_err = errors.New( "too many redirects" ) }
				return
			},
		},
	}
	return
}

// Fetch downloads source and parses it. notModified is true when the server
// says nothing changed since the last successful fetch of the same address;
// entries is then empty.
func ( fetcher *Fetcher ) Fetch( ctx context.Context , source string ) ( entries []Raw , notModified bool , err error ) {
	parsed , parse_err := url.Parse( source )
	if parse_err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		err = fmt.Errorf( "puzzles url must be https: %q" , source )
		return
	}
	if fetcher.url != source { fetcher.etag = "" }

	request , err := http.NewRequestWithContext( ctx , http.MethodGet , source , nil )
	if err != nil { return }
	if fetcher.etag != "" { request.Header.Set( "If-None-Match" , fetcher.etag ) }

	response , err := fetcher.Client.Do( request )
	if err != nil { return }
	defer response.Body.Close()

	if response.StatusCode == http.StatusNotModified {
		notModified = true
		return
	}
	if response.StatusCode != http.StatusOK {
		err = fmt.Errorf( "%s answered %s" , parsed.Host , response.Status )
		return
	}

	raw , err := io.ReadAll( io.LimitReader( response.Body , MaxImportBytes + 1 ) )
	if err != nil { return }
	if len( raw ) > MaxImportBytes {
		err = fmt.Errorf( "download is larger than %d bytes" , MaxImportBytes )
		return
	}
	if entries , err = ParseList( raw ); err != nil { return }

	fetcher.url = source
	fetcher.etag = strings.TrimSpace( response.Header.Get( "ETag" ) )
	return
}
