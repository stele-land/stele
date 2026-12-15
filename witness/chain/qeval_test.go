package chain

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

const realm = "gno.land/r/stele/stele"

var (
	hashA = strings.Repeat("ab", 32)
	zeros = strings.Repeat("00", 32)
)

// node answers vm/qeval like a gno.land node, using eval for the result.
func node(t *testing.T, eval func(expr string) (string, string)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string            `json:"method"`
			Params map[string]string `json:"params"`
		}
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &req); err != nil || req.Method != "abci_query" || req.Params["path"] != "vm/qeval" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		q, _ := base64.StdEncoding.DecodeString(req.Params["data"])
		expr, ok := strings.CutPrefix(string(q), realm+".")
		if !ok {
			t.Errorf("query %q not on %s", q, realm)
		}
		data, errMsg := eval(expr)
		errJSON, dataJSON := "null", "null"
		if errMsg != "" {
			errJSON = fmt.Sprintf(`{"@type":"/abci.StringError","value":%q}`, errMsg)
		} else {
			dataJSON = strconv.Quote(base64.StdEncoding.EncodeToString([]byte(data)))
		}
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":1,"result":{"response":{"ResponseBase":{"Error":%s,"Data":%s,"Events":null,"Log":"","Info":""}}}}`, errJSON, dataJSON)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func gnoString(s string) string { return "(" + strconv.Quote(s) + " string)" }

func TestParseCaptures(t *testing.T) {
	got, err := ParseCaptures("1 once 0 1796040000 0 0 - - https://e.com/a\n2 page 60 1796036400 1796040000 1 1 " + hashA + " https://e.com/b?x=1\n3 post 0 1796036400 1796043600 2 1 " + zeros + " https://x.com/a/status/9\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d captures", len(got))
	}
	if c := got[0]; c.ID != 1 || c.Kind != "once" || c.StartWindow != 1796040000 || c.LastWindow != 0 || c.LastNormVersion != "" || c.LastTextHash != nil || c.URL != "https://e.com/a" {
		t.Errorf("capture 1 = %+v", c)
	}
	if c := got[1]; c.EveryMinutes != 60 || c.StartWindow != 1796036400 || c.LastStatus != 1 || c.LastNormVersion != "1" || c.LastTextHash == nil || c.LastTextHash[0] != 0xab || c.URL != "https://e.com/b?x=1" {
		t.Errorf("capture 2 = %+v", c)
	}
	if c := got[2]; c.Kind != "post" || c.LastStatus != 2 || c.LastTextHash == nil || *c.LastTextHash != [32]byte{} {
		t.Errorf("capture 3 = %+v", c)
	}
	dash, err := ParseCaptures("4 once 0 1796040000 1796040000 1 - " + hashA + " https://e.com/c")
	if err != nil || len(dash) != 1 || dash[0].LastNormVersion != "-" || dash[0].LastTextHash == nil {
		t.Errorf("certified receipt with normVersion \"-\": %+v, %v", dash, err)
	}
	if got, err := ParseCaptures(""); err != nil || len(got) != 0 {
		t.Errorf("empty = %v, %v", got, err)
	}
}

func TestParseCapturesRejects(t *testing.T) {
	for _, in := range []string{
		"1 once 0 1 0 0 - - https://e.com/a b",
		"1 once 0 1 0 0 - -",
		"x once 0 1 0 0 - - https://e.com",
		"1 daily 0 1 0 0 - - https://e.com",
		"1 page 60 1 5 1 1 abcd https://e.com",
		"1 once 0 1 5 300 1 " + hashA + " https://e.com",
		"1 once 0 1 5 1 1 - https://e.com",
		"1 once 0 1 5 0 1 " + hashA + " https://e.com",
		"1 once 0 1 0 0 - " + hashA + " https://e.com",
		"1 once 0 1 0 1 - - https://e.com",
		"1 once 0 1 0 0 1 - https://e.com",
		"2 once 0 1 0 0 - - https://e.com\n1 once 0 1 0 0 - - https://e.com",
	} {
		if _, err := ParseCaptures(in); err == nil {
			t.Errorf("ParseCaptures(%q) accepted", in)
		}
	}
}

func TestCapturesReadsAllPages(t *testing.T) {
	var lines []string
	for id := 1; id <= PageSize+5; id++ {
		lines = append(lines, fmt.Sprintf("%d once 0 1796040000 0 0 - - https://e.com/%d", id, id))
	}
	var calls []string
	srv := node(t, func(expr string) (string, string) {
		calls = append(calls, expr)
		var after, limit int
		if _, err := fmt.Sscanf(expr, "Captures(%d, %d)", &after, &limit); err != nil {
			return "", "bad expr " + expr
		}
		end := min(after+limit, len(lines))
		return gnoString(strings.Join(lines[after:end], "\n")), ""
	})
	got, err := NewClient(srv.URL).Captures(context.Background(), realm)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != PageSize+5 || got[PageSize].ID != PageSize+1 {
		t.Fatalf("got %d captures", len(got))
	}
	want := []string{"Captures(0, 100)", "Captures(100, 100)"}
	if fmt.Sprint(calls) != fmt.Sprint(want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
}

func TestCapturesStopsOnRepeatedIDs(t *testing.T) {
	srv := node(t, func(string) (string, string) {
		var lines []string
		for id := 1; id <= PageSize; id++ {
			lines = append(lines, fmt.Sprintf("%d once 0 1796040000 0 0 - - https://e.com", id))
		}
		return gnoString(strings.Join(lines, "\n")), ""
	})
	if _, err := NewClient(srv.URL).Captures(context.Background(), realm); err == nil {
		t.Fatal("want an error when the realm ignores afterID")
	}
}

func TestQEvalErrors(t *testing.T) {
	srv := node(t, func(expr string) (string, string) {
		if expr == "Captures(0, 100)" {
			return "", "name Captures not declared:\n--- preprocess stack ---"
		}
		return "(42 uint64)", ""
	})
	c := NewClient(srv.URL)
	_, err := c.Captures(context.Background(), realm)
	if err == nil || !strings.Contains(err.Error(), "name Captures not declared") || strings.Contains(err.Error(), "preprocess") {
		t.Fatalf("err = %v", err)
	}
	if _, err := c.QEvalString(context.Background(), realm, "Count()"); err == nil {
		t.Fatal("want an error for a non-string result")
	}
}
