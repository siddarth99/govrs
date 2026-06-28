package govrs_test

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/siddarth99/govrs"
)

// Example shows the full write-then-read workflow with the public API.
func Example() {
	dir, err := os.MkdirTemp("", "govrs-example")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "example.vrs")

	// Write a small sensor stream.
	w := govrs.NewWriter()
	s := w.CreateStream(240, "example/counter")
	s.SetRecordFormat(govrs.RecordTypeData, 1,
		govrs.Field{Name: "counter", Type: govrs.FieldInt64})
	for i := 0; i < 3; i++ {
		s.CreateRecord(govrs.RecordTypeData, float64(i), map[string]any{
			"counter": int64(i),
		})
	}
	if err := w.WriteToFile(path); err != nil {
		panic(err)
	}
	w.Close()

	// Read it back.
	r, err := govrs.Open(path)
	if err != nil {
		panic(err)
	}
	defer r.Close()

	for rec, err := range r.Records() {
		if err != nil {
			panic(err)
		}
		if rec.Type == govrs.RecordTypeData {
			fmt.Printf("counter=%v\n", rec.Metadata[0]["counter"])
		}
	}
	// Output:
	// counter=0
	// counter=1
	// counter=2
}
