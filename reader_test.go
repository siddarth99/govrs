package govrs

import (
	"os"
	"testing"
)

// sampleVRS points at a sample file shipped with pyvrs/vrs for read tests.
const sampleVRS = "../pyvrs/test/test_data/synthetic.vrs"

func openSample(t *testing.T) *Reader {
	t.Helper()
	if _, err := os.Stat(sampleVRS); err != nil {
		t.Skipf("sample file not available: %v", err)
	}
	r, err := Open(sampleVRS)
	if err != nil {
		t.Fatalf("open sample: %v", err)
	}
	return r
}

func TestReadSampleOverview(t *testing.T) {
	r := openSample(t)
	defer r.Close()

	n := r.NumRecords()
	if n <= 0 {
		t.Fatalf("expected records, got %d", n)
	}
	t.Logf("records=%d file_tags=%v", n, r.FileTags())

	streams := r.Streams()
	if len(streams) == 0 {
		t.Fatal("expected at least one stream")
	}
	for _, s := range streams {
		info, err := r.StreamInfo(s)
		if err != nil {
			t.Fatalf("stream info %s: %v", s, err)
		}
		t.Logf("stream %s: name=%q flavor=%q config=%d data=%d tags=%v",
			s, info.TypeName, info.Flavor, info.ConfigurationCount, info.DataCount, r.StreamTags(s))
	}
}

func TestReadSampleRecords(t *testing.T) {
	r := openSample(t)
	defer r.Close()

	var dumped int
	for rec, err := range r.Records() {
		if err != nil {
			t.Fatalf("iterate: %v", err)
		}
		if rec.Type == RecordTypeData && dumped < 3 {
			t.Logf("rec[%d] %s @%.3f meta=%v images=%d audio=%d custom=%d",
				rec.Index, rec.StreamID, rec.Timestamp, rec.Metadata, len(rec.Images), len(rec.Audio), len(rec.Custom))
			dumped++
		}
	}
}
