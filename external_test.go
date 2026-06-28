// These tests live in the external (black-box) test package: they import govrs
// the way a third-party consumer would and exercise only its public API.
package govrs_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/siddarth99/govrs"
)

const (
	sampleSynthetic = "../pyvrs/test/test_data/synthetic.vrs"
	sampleFile      = "../vrs/vrs/oss/test_data/VRS_Files/sample_file.vrs"
)

func openSample(t *testing.T, path string) *govrs.Reader {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Skipf("sample %s not available: %v", path, err)
	}
	r, err := govrs.Open(path)
	if err != nil {
		t.Fatalf("Open(%s): %v", path, err)
	}
	return r
}

// TestStreamIDParsing covers the StreamID value type a consumer manipulates.
func TestStreamIDParsing(t *testing.T) {
	id, err := govrs.ParseStreamID("1201-3")
	if err != nil {
		t.Fatalf("ParseStreamID: %v", err)
	}
	if id.TypeID != 1201 || id.InstanceID != 3 {
		t.Errorf("got %+v, want {1201 3}", id)
	}
	if id.String() != "1201-3" {
		t.Errorf("String() = %q, want 1201-3", id.String())
	}
	for _, bad := range []string{"", "abc", "12-", "-3", "x-1", "1-y"} {
		if _, err := govrs.ParseStreamID(bad); err == nil {
			t.Errorf("ParseStreamID(%q) should have failed", bad)
		}
	}
}

func TestRecordTypeString(t *testing.T) {
	cases := map[govrs.RecordType]string{
		govrs.RecordTypeData:          "data",
		govrs.RecordTypeConfiguration: "configuration",
		govrs.RecordTypeState:         "state",
		govrs.RecordTypeAny:           "any",
	}
	for rt, want := range cases {
		if rt.String() != want {
			t.Errorf("RecordType(%d).String() = %q, want %q", rt, rt.String(), want)
		}
	}
}

// TestOpenErrors verifies the error paths a consumer must handle.
func TestOpenErrors(t *testing.T) {
	if _, err := govrs.Open("/no/such/file.vrs"); err == nil {
		t.Error("expected error opening a missing file")
	}

	// Opening a non-VRS file should also fail cleanly.
	tmp := filepath.Join(t.TempDir(), "not.vrs")
	if err := os.WriteFile(tmp, []byte("hello, not a vrs file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := govrs.Open(tmp); err == nil {
		t.Error("expected error opening a non-VRS file")
	}
}

// TestReadOutOfRange checks bounds handling for ReadRecord.
func TestReadOutOfRange(t *testing.T) {
	r := openSample(t, sampleSynthetic)
	defer r.Close()
	if _, err := r.ReadRecord(r.NumRecords() + 1000); err == nil {
		t.Error("expected error reading an out-of-range index")
	}
}

// TestConsumerIterateAndFilter mirrors a common usage pattern: iterate all
// records and tally them by stream and type without reading every payload.
func TestConsumerIterateAndFilter(t *testing.T) {
	r := openSample(t, sampleSynthetic)
	defer r.Close()

	perType := map[govrs.RecordType]int{}
	var iterated int
	for rec, err := range r.Records() {
		if err != nil {
			t.Fatalf("iterate: %v", err)
		}
		perType[rec.Type]++
		iterated++
	}
	if iterated != r.NumRecords() {
		t.Errorf("iterated %d records, NumRecords()=%d", iterated, r.NumRecords())
	}
	if perType[govrs.RecordTypeData] == 0 {
		t.Error("expected some data records")
	}

	// Cross-check counts against the per-stream API for one stream.
	streams := r.Streams()
	if len(streams) == 0 {
		t.Fatal("no streams")
	}
	s := streams[0]
	total := r.NumRecordsForStream(s, govrs.RecordTypeAny)
	parts := r.NumRecordsForStream(s, govrs.RecordTypeConfiguration) +
		r.NumRecordsForStream(s, govrs.RecordTypeState) +
		r.NumRecordsForStream(s, govrs.RecordTypeData)
	if total != parts {
		t.Errorf("stream %s: any=%d but config+state+data=%d", s, total, parts)
	}
}

// TestConsumerSeekByTime exercises the time-based lookups.
func TestConsumerSeekByTime(t *testing.T) {
	r := openSample(t, sampleSynthetic)
	defer r.Close()

	// Pick a data stream.
	var stream govrs.StreamID
	for _, s := range r.Streams() {
		if r.NumRecordsForStream(s, govrs.RecordTypeData) > 0 {
			stream = s
			break
		}
	}

	mid := (r.FirstDataRecordTime() + r.LastDataRecordTime()) / 2
	idx, ok := r.RecordIndexByTime(stream, govrs.RecordTypeData, mid)
	if !ok {
		t.Fatalf("no record for %s at/after %g", stream, mid)
	}
	rec, err := r.ReadRecordByTime(stream, govrs.RecordTypeData, mid)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Index != idx {
		t.Errorf("ReadRecordByTime index %d != RecordIndexByTime %d", rec.Index, idx)
	}
	if rec.StreamID != stream {
		t.Errorf("got stream %s, want %s", rec.StreamID, stream)
	}
	if rec.Timestamp < mid {
		t.Errorf("record timestamp %g is before the requested %g", rec.Timestamp, mid)
	}
}

// TestConsumerReadImages reads a real camera stream and checks image blocks
// come back with a populated spec and bytes.
func TestConsumerReadImages(t *testing.T) {
	r := openSample(t, sampleFile)
	defer r.Close()

	var withImage *govrs.Record
	for rec, err := range r.Records() {
		if err != nil {
			t.Fatalf("iterate: %v", err)
		}
		if len(rec.Images) > 0 {
			withImage = rec
			break
		}
	}
	if withImage == nil {
		t.Skip("sample has no image records")
	}
	img := withImage.Images[0]
	if img.Spec.Width == 0 || img.Spec.Height == 0 {
		t.Errorf("image spec has no dimensions: %+v", img.Spec)
	}
	if len(img.Data) == 0 {
		t.Error("image block has no bytes")
	}
	t.Logf("image %dx%d format=%s pixel=%s bytes=%d",
		img.Spec.Width, img.Spec.Height, img.Spec.ImageFormat, img.Spec.PixelFormat, len(img.Data))
}

// TestConsumerWriteThenRead is the end-to-end workflow a consumer would follow:
// build a file with the writer, then open and verify it with the reader.
func TestConsumerWriteThenRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "consumer.vrs")

	w := govrs.NewWriter()
	w.SetTag("app", "consumer-test")

	s := w.CreateStream(240, "consumer/sensor")
	if err := s.SetRecordFormat(govrs.RecordTypeConfiguration, 1,
		govrs.Field{Name: "rate", Type: govrs.FieldDouble}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRecordFormat(govrs.RecordTypeData, 1,
		govrs.Field{Name: "n", Type: govrs.FieldInt32},
		govrs.Field{Name: "note", Type: govrs.FieldString}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateRecord(govrs.RecordTypeConfiguration, 0, map[string]any{"rate": 50.0}); err != nil {
		t.Fatal(err)
	}
	const count = 10
	for i := 0; i < count; i++ {
		if err := s.CreateRecord(govrs.RecordTypeData, float64(i+1), map[string]any{
			"n":    int32(i * 10),
			"note": "ok",
		}); err != nil {
			t.Fatal(err)
		}
	}
	streamID := s.ID()
	if err := w.WriteToFile(path); err != nil {
		t.Fatalf("WriteToFile: %v", err)
	}
	w.Close()

	r, err := govrs.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer r.Close()

	if got := r.FileTags()["app"]; got != "consumer-test" {
		t.Errorf("file tag app=%q, want consumer-test", got)
	}
	if n := r.NumRecordsForStream(streamID, govrs.RecordTypeData); n != count {
		t.Errorf("data records = %d, want %d", n, count)
	}

	// Spot-check the 7th data record's values.
	rec, err := r.ReadRecordByTime(streamID, govrs.RecordTypeData, 7.0)
	if err != nil {
		t.Fatal(err)
	}
	md := rec.Metadata[0]
	if v, _ := md["n"].(float64); v != 60 {
		t.Errorf("n = %v, want 60", md["n"])
	}
	if v, _ := md["note"].(string); v != "ok" {
		t.Errorf("note = %v, want ok", md["note"])
	}
}
