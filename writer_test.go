package govrs

import (
	"path/filepath"
	"testing"
)

// Recordable type ids used in the tests (see vrs::RecordableTypeId).
const (
	typeSensor = RecordableTypeID(240) // SensorRecordableClass
	typeImage  = RecordableTypeID(100) // ImageStream
	// PixelFormat::GREY8 == 1
	pixelGrey8 = 1
)

func TestWriteReadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "roundtrip.vrs")

	// --- write ---
	w := NewWriter()
	w.SetTag("creator", "govrs_test")

	// Metadata stream: config + data records.
	sensor := w.CreateStream(typeSensor, "govrs/test/sensor")
	sensor.SetTag("device", "thermo-1")
	if err := sensor.SetRecordFormat(RecordTypeConfiguration, 1,
		Field{"sample_rate", FieldDouble}); err != nil {
		t.Fatal(err)
	}
	if err := sensor.SetRecordFormat(RecordTypeData, 1,
		Field{"counter", FieldInt32},
		Field{"temperature", FieldDouble},
		Field{"label", FieldString},
		Field{"window", FieldDoubleArray}); err != nil {
		t.Fatal(err)
	}
	if err := sensor.CreateRecord(RecordTypeConfiguration, 0.0, map[string]any{
		"sample_rate": 100.0,
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := sensor.CreateRecord(RecordTypeData, float64(i+1), map[string]any{
			"counter":     int32(i),
			"temperature": 20.0 + float64(i),
			"label":       "sample",
			"window":      []float64{1.5, 2.5, 3.5},
		}); err != nil {
			t.Fatal(err)
		}
	}

	// Image stream: 4x4 GREY8 raw images, spec from config conventions.
	img := w.CreateStream(typeImage, "govrs/test/image")
	if err := img.SetRecordFormat(RecordTypeConfiguration, 1,
		Field{"image_width", FieldUint32},
		Field{"image_height", FieldUint32},
		Field{"image_pixel_format", FieldUint32}); err != nil {
		t.Fatal(err)
	}
	if err := img.SetImageRecordFormat(RecordTypeData, 1,
		Field{"frame", FieldInt32}); err != nil {
		t.Fatal(err)
	}
	if err := img.CreateRecord(RecordTypeConfiguration, 0.0, map[string]any{
		"image_width":        uint32(4),
		"image_height":       uint32(4),
		"image_pixel_format": uint32(pixelGrey8),
	}); err != nil {
		t.Fatal(err)
	}
	pixels := make([]byte, 16)
	for i := range pixels {
		pixels[i] = byte(i * 7)
	}
	if err := img.CreateImageRecord(RecordTypeData, 1.0, map[string]any{"frame": int32(0)}, pixels); err != nil {
		t.Fatal(err)
	}

	// Capture stream ids before closing the writer (which frees the streams).
	sensorID := sensor.ID()
	imgID := img.ID()

	if err := w.WriteToFile(path); err != nil {
		t.Fatalf("write: %v", err)
	}
	w.Close()

	// --- read back ---
	r, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer r.Close()

	if got := r.FileTags()["creator"]; got != "govrs_test" {
		t.Errorf("file tag creator = %q, want govrs_test", got)
	}
	if len(r.Streams()) != 2 {
		t.Fatalf("streams = %v, want 2", r.Streams())
	}

	if got := r.StreamTags(sensorID)["device"]; got != "thermo-1" {
		t.Errorf("stream tag device = %q, want thermo-1", got)
	}
	if n := r.NumRecordsForStream(sensorID, RecordTypeData); n != 3 {
		t.Errorf("sensor data records = %d, want 3", n)
	}

	// Verify a sensor data record's metadata round-trips.
	rec, err := r.ReadRecordByTime(sensorID, RecordTypeData, 2.0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Metadata) != 1 {
		t.Fatalf("metadata blocks = %d, want 1", len(rec.Metadata))
	}
	md := rec.Metadata[0]
	if got := toF(md["counter"]); got != 1 {
		t.Errorf("counter = %v, want 1", md["counter"])
	}
	if got := toF(md["temperature"]); got != 21.0 {
		t.Errorf("temperature = %v, want 21", md["temperature"])
	}
	if got, _ := md["label"].(string); got != "sample" {
		t.Errorf("label = %v, want sample", md["label"])
	}
	if win, ok := md["window"].([]any); !ok || len(win) != 3 || toF(win[0]) != 1.5 {
		t.Errorf("window = %v, want [1.5 2.5 3.5]", md["window"])
	}

	// Verify the image record round-trips.
	imgRec, err := r.ReadRecordByTime(imgID, RecordTypeData, 1.0)
	if err != nil {
		t.Fatal(err)
	}
	if len(imgRec.Images) != 1 {
		t.Fatalf("image blocks = %d, want 1", len(imgRec.Images))
	}
	ib := imgRec.Images[0]
	if ib.Spec.Width != 4 || ib.Spec.Height != 4 {
		t.Errorf("image dims = %dx%d, want 4x4", ib.Spec.Width, ib.Spec.Height)
	}
	if len(ib.Data) != 16 {
		t.Fatalf("image bytes = %d, want 16", len(ib.Data))
	}
	for i, b := range ib.Data {
		if b != byte(i*7) {
			t.Errorf("image byte %d = %d, want %d", i, b, byte(i*7))
			break
		}
	}
}

func toF(v any) float64 {
	f, _ := v.(float64)
	return f
}
