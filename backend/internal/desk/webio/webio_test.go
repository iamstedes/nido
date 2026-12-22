package webio

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	Fail(rec, http.StatusConflict, "too late")
	if rec.Code != http.StatusConflict || rec.Body.String() != `{"error":"too late"}`+"\n" || rec.Header().Get("Content-Type") != "application/json" {
		t.Errorf("%d %q %v", rec.Code, rec.Body, rec.Header())
	}
	rec = httptest.NewRecorder()
	JSON(rec, http.StatusOK, make(chan int))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("not JSON: %d", rec.Code)
	}
}

func TestStream(t *testing.T) {
	rec := httptest.NewRecorder()
	s, err := OpenStream(rec)
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{s.Send("tree", "", []byte(`{}`)), s.Send("journal", "7", []byte(`{"seq":7}`)), s.Ping()} {
		if err != nil {
			t.Error(err)
		}
	}
	want := "event: tree\ndata: {}\n\nid: 7\nevent: journal\ndata: {\"seq\":7}\n\n: ping\n\n"
	if rec.Body.String() != want || !rec.Flushed || rec.Header().Get("Content-Type") != "text/event-stream" {
		t.Errorf("%q", rec.Body)
	}
	// a writer that can't stream gets an error, not half a stream
	rec = httptest.NewRecorder()
	if _, err := OpenStream(struct{ http.ResponseWriter }{rec}); err == nil || rec.Code != http.StatusInternalServerError {
		t.Errorf("%v %d", err, rec.Code)
	}
}
