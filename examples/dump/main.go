// Command dump prints an overview of a VRS file: its tags, streams, and the
// first few records of each kind. It is a tiny analogue of the `vrs` CLI.
//
// Usage: dump <file.vrs>
package main

import (
	"fmt"
	"os"

	"github.com/siddarth99/govrs"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: dump <file.vrs>")
		os.Exit(2)
	}

	r, err := govrs.Open(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	defer r.Close()

	fmt.Printf("%s\n", os.Args[1])
	fmt.Printf("records: %d   time range: %.3f .. %.3f\n",
		r.NumRecords(), r.FirstDataRecordTime(), r.LastDataRecordTime())

	if tags := r.FileTags(); len(tags) > 0 {
		fmt.Println("file tags:")
		for k, v := range tags {
			fmt.Printf("  %s = %s\n", k, v)
		}
	}

	fmt.Println("streams:")
	for _, s := range r.Streams() {
		info, _ := r.StreamInfo(s)
		fmt.Printf("  %s  %s  flavor=%q  config=%d state=%d data=%d\n",
			s, info.TypeName, info.Flavor, info.ConfigurationCount, info.StateCount, info.DataCount)
	}

	fmt.Println("first records:")
	shown := 0
	for rec, err := range r.Records() {
		if err != nil {
			fmt.Fprintln(os.Stderr, "read error:", err)
			break
		}
		if shown >= 8 {
			break
		}
		fmt.Printf("  [%d] %s %-13s @%.3f  meta=%d images=%d audio=%d custom=%d\n",
			rec.Index, rec.StreamID, rec.Type, rec.Timestamp,
			len(rec.Metadata), len(rec.Images), len(rec.Audio), len(rec.Custom))
		if len(rec.Metadata) > 0 {
			fmt.Printf("        %v\n", rec.Metadata[0])
		}
		shown++
	}
}
