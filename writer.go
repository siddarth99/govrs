package govrs

/*
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"fmt"
	"runtime"
	"unsafe"
)

// FieldType is the type of a metadata field in a record format.
type FieldType int

const (
	FieldDouble      FieldType = C.GOVRS_FIELD_DOUBLE
	FieldFloat       FieldType = C.GOVRS_FIELD_FLOAT
	FieldInt32       FieldType = C.GOVRS_FIELD_INT32
	FieldInt64       FieldType = C.GOVRS_FIELD_INT64
	FieldUint32      FieldType = C.GOVRS_FIELD_UINT32
	FieldUint64      FieldType = C.GOVRS_FIELD_UINT64
	FieldString      FieldType = C.GOVRS_FIELD_STRING
	FieldDoubleArray FieldType = C.GOVRS_FIELD_DOUBLE_ARRAY
	FieldInt32Array  FieldType = C.GOVRS_FIELD_INT32_ARRAY
)

// Field declares a metadata field: a name and a type.
type Field struct {
	Name string
	Type FieldType
}

// CompressionPreset selects the per-stream compression. Values match
// vrs::CompressionPreset.
type CompressionPreset int

const (
	CompressionNone       CompressionPreset = 0
	CompressionLz4Fast    CompressionPreset = 1
	CompressionLz4Tight   CompressionPreset = 2
	CompressionZstdFaster CompressionPreset = 3
	CompressionZstdMedium CompressionPreset = 6
	CompressionZstdTight  CompressionPreset = 10
	// CompressionDefault is VRS's default preset (ZstdFaster).
	CompressionDefault CompressionPreset = CompressionZstdFaster
)

// Writer creates a VRS file. Build streams and records, then call WriteToFile.
// It is not safe for concurrent use.
type Writer struct {
	h *C.govrs_writer
}

// NewWriter creates a new, empty writer.
func NewWriter() *Writer {
	w := &Writer{h: C.govrs_writer_new()}
	runtime.SetFinalizer(w, (*Writer).Close)
	return w
}

// SetTag sets a file-level tag. Call before WriteToFile.
func (w *Writer) SetTag(name, value string) {
	cn, cv := C.CString(name), C.CString(value)
	defer C.free(unsafe.Pointer(cn))
	defer C.free(unsafe.Pointer(cv))
	C.govrs_writer_set_tag(w.h, cn, cv)
}

// CreateStream adds a stream (recordable) of the given recordable type id with
// an optional flavor.
func (w *Writer) CreateStream(typeID RecordableTypeID, flavor string) *Stream {
	cf := C.CString(flavor)
	defer C.free(unsafe.Pointer(cf))
	h := C.govrs_writer_create_stream(w.h, C.int(typeID), cf)
	return &Stream{h: h, w: w}
}

// WriteToFile writes all created records to path and closes the file.
func (w *Writer) WriteToFile(path string) error {
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	if code := int(C.govrs_writer_write_to_file(w.h, cp)); code != 0 {
		return fmt.Errorf("govrs: write %q: %w", path, errorFromCode(code))
	}
	return nil
}

// Close frees the writer. It is safe to call multiple times.
func (w *Writer) Close() error {
	if w.h != nil {
		C.govrs_writer_free(w.h)
		w.h = nil
		runtime.SetFinalizer(w, nil)
	}
	return nil
}

// Stream is a writable stream within a Writer. It is owned by its Writer.
type Stream struct {
	h *C.govrs_stream
	w *Writer
}

// SetRecordFormat defines the metadata layout for a record type.
func (s *Stream) SetRecordFormat(t RecordType, version uint32, fields ...Field) error {
	return s.setRecordFormat(t, version, false, fields)
}

// SetImageRecordFormat defines a record type carrying the given metadata fields
// followed by a raw image content block. The image's dimensions and pixel
// format are resolved from the stream's configuration record, which must define
// the conventional fields ImageWidth, ImageHeight and ImagePixelFormat.
func (s *Stream) SetImageRecordFormat(t RecordType, version uint32, fields ...Field) error {
	return s.setRecordFormat(t, version, true, fields)
}

func (s *Stream) setRecordFormat(t RecordType, version uint32, hasImage bool, fields []Field) error {
	if code := int(C.govrs_stream_begin_format(s.h, C.int(t), C.uint32_t(version))); code != 0 {
		return fmt.Errorf("govrs: begin format: code %d", code)
	}
	for _, f := range fields {
		cn := C.CString(f.Name)
		code := int(C.govrs_stream_add_field(s.h, C.int(t), cn, C.int(f.Type), 0))
		C.free(unsafe.Pointer(cn))
		if code != 0 {
			return fmt.Errorf("govrs: add field %q: code %d", f.Name, code)
		}
	}
	if hasImage {
		C.govrs_stream_set_has_image(s.h, C.int(t))
	}
	if code := int(C.govrs_stream_end_format(s.h, C.int(t))); code != 0 {
		return fmt.Errorf("govrs: end format: code %d", code)
	}
	return nil
}

// SetTag sets a stream tag. Call before WriteToFile.
func (s *Stream) SetTag(name, value string) {
	cn, cv := C.CString(name), C.CString(value)
	defer C.free(unsafe.Pointer(cn))
	defer C.free(unsafe.Pointer(cv))
	C.govrs_stream_set_tag(s.h, cn, cv)
}

// SetCompression sets the stream's compression preset.
func (s *Stream) SetCompression(preset CompressionPreset) {
	C.govrs_stream_set_compression(s.h, C.int(preset))
}

// ID returns the stream's id (valid once the stream is created).
func (s *Stream) ID() StreamID {
	id, _ := ParseStreamID(goStringFree(C.govrs_stream_id(s.h)))
	return id
}

// CreateRecord stages the given field values and creates a record of type t at
// timestamp ts. Field values are matched to the format by name; their Go types
// must be compatible with the declared field types (numbers, string, []float64,
// []int32).
func (s *Stream) CreateRecord(t RecordType, ts float64, fields map[string]any) error {
	return s.CreateImageRecord(t, ts, fields, nil)
}

// CreateImageRecord is like CreateRecord but appends a raw image content block.
// The record format must have been declared with SetImageRecordFormat.
func (s *Stream) CreateImageRecord(t RecordType, ts float64, fields map[string]any, image []byte) error {
	for name, v := range fields {
		if err := s.stage(t, name, v); err != nil {
			return err
		}
	}
	var imgPtr *C.uint8_t
	var imgLen C.size_t
	if len(image) > 0 {
		imgPtr = (*C.uint8_t)(unsafe.Pointer(&image[0]))
		imgLen = C.size_t(len(image))
	}
	code := int(C.govrs_stream_create_record(s.h, C.int(t), C.double(ts), imgPtr, imgLen))
	runtime.KeepAlive(image)
	if code != 0 {
		return fmt.Errorf("govrs: create %s record: code %d", t, code)
	}
	return nil
}

func (s *Stream) stage(t RecordType, name string, v any) error {
	cn := C.CString(name)
	defer C.free(unsafe.Pointer(cn))

	var code C.int
	switch val := v.(type) {
	case float64:
		code = C.govrs_stream_stage_double(s.h, C.int(t), cn, C.double(val))
	case float32:
		code = C.govrs_stream_stage_double(s.h, C.int(t), cn, C.double(val))
	case int:
		code = C.govrs_stream_stage_int(s.h, C.int(t), cn, C.int64_t(val))
	case int32:
		code = C.govrs_stream_stage_int(s.h, C.int(t), cn, C.int64_t(val))
	case int64:
		code = C.govrs_stream_stage_int(s.h, C.int(t), cn, C.int64_t(val))
	case uint32:
		code = C.govrs_stream_stage_int(s.h, C.int(t), cn, C.int64_t(val))
	case uint64:
		code = C.govrs_stream_stage_int(s.h, C.int(t), cn, C.int64_t(val))
	case string:
		cv := C.CString(val)
		code = C.govrs_stream_stage_string(s.h, C.int(t), cn, cv)
		C.free(unsafe.Pointer(cv))
	case []float64:
		code = stageDoubleArray(s.h, t, cn, val)
	case []int32:
		code = stageInt32Array(s.h, t, cn, val)
	default:
		return fmt.Errorf("govrs: unsupported field type %T for %q", v, name)
	}
	if code != 0 {
		return fmt.Errorf("govrs: stage field %q: no matching field of compatible type", name)
	}
	return nil
}

func stageDoubleArray(h *C.govrs_stream, t RecordType, cn *C.char, vals []float64) C.int {
	if len(vals) == 0 {
		return C.govrs_stream_stage_double_array(h, C.int(t), cn, nil, 0)
	}
	return C.govrs_stream_stage_double_array(h, C.int(t), cn, (*C.double)(unsafe.Pointer(&vals[0])), C.size_t(len(vals)))
}

func stageInt32Array(h *C.govrs_stream, t RecordType, cn *C.char, vals []int32) C.int {
	if len(vals) == 0 {
		return C.govrs_stream_stage_int32_array(h, C.int(t), cn, nil, 0)
	}
	return C.govrs_stream_stage_int32_array(h, C.int(t), cn, (*C.int32_t)(unsafe.Pointer(&vals[0])), C.size_t(len(vals)))
}
