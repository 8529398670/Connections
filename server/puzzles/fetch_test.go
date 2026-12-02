package puzzles

import (
	context "context"
	fmt "fmt"
	http "net/http"
	httptest "net/http/httptest"
	strings "strings"
	testing "testing"
)

const sampleList = `[{"id":1,"date":"2023-06-12","answers":[
{"level":0,"group":"A","members":["a1","a2","a3","a4"]},
{"level":1,"group":"B","members":["b1","b2","b3","b4"]},
{"level":2,"group":"C","members":["c1","c2","c3","c4"]},
{"level":3,"group":"D","members":["d1","d2","d3","d4"]}]}]`

func testFetcher( server *httptest.Server ) ( fetcher *Fetcher ) {
	fetcher = NewFetcher()
	fetcher.Client = server.Client()
	fetcher.Client.CheckRedirect = NewFetcher().Client.CheckRedirect
	return
}

func TestFetchDownloadsAndRemembersETag( t *testing.T ) {
	hits := 0
	server := httptest.NewTLSServer( http.HandlerFunc( func( w http.ResponseWriter , r *http.Request ) {
		hits++
		if r.Header.Get( "If-None-Match" ) == `"v1"` {
			w.WriteHeader( http.StatusNotModified )
			return
		}
		w.Header().Set( "ETag" , `"v1"` )
		fmt.Fprint( w , sampleList )
	} ) )
	defer server.Close()
	fetcher := testFetcher( server )

	entries , unchanged , err := fetcher.Fetch( context.Background() , server.URL )
	if err != nil || unchanged || len( entries ) != 1 { t.Fatalf( "first fetch: %v %v %d" , err , unchanged , len( entries ) ) }
	if _ , ok := Normalize( entries[ 0 ] ); ok == false { t.Fatal( "fetched board does not normalize" ) }

	_ , unchanged , err = fetcher.Fetch( context.Background() , server.URL )
	if err != nil || unchanged == false { t.Fatalf( "second fetch should be a 304: %v %v" , err , unchanged ) }
	if hits != 2 { t.Fatalf( "hits = %d" , hits ) }
}

func TestFetchRefusals( t *testing.T ) {
	cases := map[string]http.HandlerFunc{
		"status": func( w http.ResponseWriter , r *http.Request ) { http.Error( w , "no" , http.StatusInternalServerError ) },
		"badjson": func( w http.ResponseWriter , r *http.Request ) { fmt.Fprint( w , "{not a list" ) },
		"toobig": func( w http.ResponseWriter , r *http.Request ) { fmt.Fprint( w , "[" + strings.Repeat( " " , MaxImportBytes + 10 ) + "]" ) },
		"plainredirect": func( w http.ResponseWriter , r *http.Request ) { http.Redirect( w , r , "http://example.invalid/x" , http.StatusFound ) },
	}
	for name , handler := range cases {
		t.Run( name , func( t *testing.T ) {
			server := httptest.NewTLSServer( handler )
			defer server.Close()
			if _ , _ , err := testFetcher( server ).Fetch( context.Background() , server.URL ); err == nil { t.Fatal( "expected an error" ) }
		} )
	}
	if _ , _ , err := NewFetcher().Fetch( context.Background() , "http://example.invalid/connections.json" ); err == nil {
		t.Fatal( "plain http url accepted" )
	}
}
