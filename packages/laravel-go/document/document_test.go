package document_test

import (
	"testing"

	"github.com/fusion-stack/laravel-go/document"
)

func roundTrip(t *testing.T, input string, transform func(doc any)) string {
	t.Helper()
	doc, err := document.Decode([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	transform(doc)
	out, err := document.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}

	return string(out)
}

func TestRenamingKeepsKeyOrderAndNumbersAsWritten(t *testing.T) {
	got := roundTrip(t,
		`{"data":{"type":"customers","attributes":{"z":1.50,"full_name":"A","email":"a@x","big":12345678901234567890}}}`,
		func(doc any) { document.RenameAttribute(doc, []string{"customers"}, "full_name", "name") })
	want := `{"data":{"type":"customers","attributes":{"z":1.50,"name":"A","email":"a@x","big":12345678901234567890}}}`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestRenamingOnlyTouchesListedTypesAndMovesErrorPointers(t *testing.T) {
	rename := func(doc any) { document.RenameAttribute(doc, []string{"customers"}, "full_name", "name") }
	if got := roundTrip(t, `{"data":[{"type":"orders","attributes":{"full_name":"A"}}]}`, rename); got != `{"data":[{"type":"orders","attributes":{"full_name":"A"}}]}` {
		t.Fatalf("renamed another type's attribute: %s", got)
	}
	got := roundTrip(t, `{"errors":[{"source":{"pointer":"/data/attributes/full_name"}},{"source":{"pointer":"/full_name/0"}},{"source":{"pointer":"/full_names"}}]}`, rename)
	want := `{"errors":[{"source":{"pointer":"/data/attributes/name"}},{"source":{"pointer":"/name/0"}},{"source":{"pointer":"/full_names"}}]}`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestRenamingOntoAnExistingKeyReplacesIt(t *testing.T) {
	object := document.NewObject("a", 1, "b", 2, "c", 3)
	object.Rename("c", "a")
	out, _ := document.Encode(object)
	if string(out) != `{"b":2,"a":3}` {
		t.Fatalf("got %s", out)
	}
}
