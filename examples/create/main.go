// Command create writes a small sample VRS file with a single sensor stream
// carrying metadata records.
//
// Usage: create <out.vrs>
package main

import (
	"fmt"
	"math"
	"os"

	"github.com/siddarth99/govrs"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: create <out.vrs>")
		os.Exit(2)
	}
	out := os.Args[1]

	w := govrs.NewWriter()
	defer w.Close()
	w.SetTag("creator", "govrs/examples/create")

	// A generic sensor stream (RecordableTypeId 240 = SensorRecordableClass).
	s := w.CreateStream(240, "govrs/example/imu")
	s.SetTag("units", "rad/s")
	s.SetCompression(govrs.CompressionDefault)

	if err := s.SetRecordFormat(govrs.RecordTypeConfiguration, 1,
		govrs.Field{Name: "sample_rate_hz", Type: govrs.FieldDouble}); err != nil {
		fail(err)
	}
	if err := s.SetRecordFormat(govrs.RecordTypeData, 1,
		govrs.Field{Name: "counter", Type: govrs.FieldInt64},
		govrs.Field{Name: "gyro", Type: govrs.FieldDoubleArray}); err != nil {
		fail(err)
	}

	if err := s.CreateRecord(govrs.RecordTypeConfiguration, 0.0, map[string]any{
		"sample_rate_hz": 200.0,
	}); err != nil {
		fail(err)
	}
	for i := 0; i < 100; i++ {
		t := float64(i) / 200.0
		if err := s.CreateRecord(govrs.RecordTypeData, t+0.001, map[string]any{
			"counter": int64(i),
			"gyro":    []float64{math.Sin(t), math.Cos(t), 0},
		}); err != nil {
			fail(err)
		}
	}

	if err := w.WriteToFile(out); err != nil {
		fail(err)
	}
	fmt.Printf("wrote %s\n", out)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
