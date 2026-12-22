package convert

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/settings"
)

// threePages is a body that paginates onto three pages.
func threePages() string {
	return "<!DOCTYPE html><html><body>" + strings.Repeat("<p>line</p>", 100) + "</body></html>"
}

// TestHeaderLoadErrorHandling checks that a header file answering 404 follows
// --load-error-handling like a page does: skip says so in the log, and abort
// fails after one fetch however many pages there are.
func TestHeaderLoadErrorHandling(t *testing.T) {
	t.Parallel()

	for _, policy := range []settings.LoadErrorHandling{settings.LoadErrorSkip, settings.LoadErrorAbort} {
		t.Run(policy.String(), func(t *testing.T) {
			t.Parallel()

			var fetches atomic.Int32

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fetches.Add(1)
				http.NotFound(w, r)
			}))
			t.Cleanup(server.Close)

			req, _ := newCommand(t, threePages(), "")
			req.Global.Header.HTMLURL = server.URL + "/header.html"
			req.Objects[0].Load.LoadErrorHandling = policy
			req.Output = io.Discard

			var log bytes.Buffer

			err := Run(t.Context(), req, &log, nil)

			if fetches.Load() != 1 {
				t.Errorf("header fetched %d times, want once", fetches.Load())
			}

			if policy == settings.LoadErrorAbort {
				if err == nil || strings.Count(err.Error(), "HTTP 404") != 1 {
					t.Errorf("abort: want one HTTP 404 error, got %v", err)
				}

				return
			}

			if err != nil || !strings.Contains(log.String(), "header/footer html: load error policy is skip") {
				t.Errorf("skip: err %v, log %q", err, log.String())
			}
		})
	}
}
