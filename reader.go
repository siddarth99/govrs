package govrs

/*
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"iter"
	"runtime"
	"unsafe"
)

// Version returns the govrs bridge version string. It is also a convenient
// smoke test that the native bridge is linked correctly.
func Version() string {
	return goStringFree(C.govrs_version())
}

// Reader reads a VRS file. It is not safe for concurrent use.
type Reader struct {
	h *C.govrs_reader
}

// Open opens the VRS file at path for reading.
func Open(path string) (*Reader, error) {
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))

	var code C.int
	h := C.govrs_reader_open(cpath, &code)
	if h == nil {
		return nil, fmt.Errorf("govrs: open %q: %w", path, errorFromCode(int(code)))
	}
	r := &Reader{h: h}
	runtime.SetFinalizer(r, (*Reader).Close)
	return r, nil
}

// NumRecords returns the total number of records in the file.
func (r *Reader) NumRecords() int {
	return int(C.govrs_reader_record_count(r.h))
}

// FileTags returns the file-level tags.
func (r *Reader) FileTags() map[string]string {
	return jsonStringMap(goStringFree(C.govrs_reader_file_tags_json(r.h)))
}

// Streams returns the stream ids present in the file.
func (r *Reader) Streams() []StreamID {
	var names []string
	_ = json.Unmarshal([]byte(goStringFree(C.govrs_reader_streams_json(r.h))), &names)
	out := make([]StreamID, 0, len(names))
	for _, n := range names {
		if id, err := ParseStreamID(n); err == nil {
			out = append(out, id)
		}
	}
	return out
}

// StreamTags returns a stream's user tags.
func (r *Reader) StreamTags(id StreamID) map[string]string {
	cid := C.CString(id.String())
	defer C.free(unsafe.Pointer(cid))
	return jsonStringMap(goStringFree(C.govrs_reader_stream_tags_json(r.h, cid)))
}

// StreamInfo returns details about a stream.
func (r *Reader) StreamInfo(id StreamID) (StreamInfo, error) {
	cid := C.CString(id.String())
	defer C.free(unsafe.Pointer(cid))
	var info StreamInfo
	if err := json.Unmarshal([]byte(goStringFree(C.govrs_reader_stream_info_json(r.h, cid))), &info); err != nil {
		return StreamInfo{}, fmt.Errorf("govrs: stream info %s: %w", id, err)
	}
	info.StreamID = id
	return info, nil
}

// NumRecordsForStream returns the number of records of the given type in a
// stream. Use RecordTypeAny to count all record types.
func (r *Reader) NumRecordsForStream(id StreamID, t RecordType) int {
	cid := C.CString(id.String())
	defer C.free(unsafe.Pointer(cid))
	return int(C.govrs_reader_stream_record_count(r.h, cid, C.int(t)))
}

// FirstDataRecordTime returns the timestamp of the first data record (0 if none).
func (r *Reader) FirstDataRecordTime() float64 {
	return float64(C.govrs_reader_first_data_time(r.h))
}

// LastDataRecordTime returns the timestamp of the last data record (0 if none).
func (r *Reader) LastDataRecordTime() float64 {
	return float64(C.govrs_reader_last_data_time(r.h))
}

// RecordIndexByTime returns the global index of the first record of the given
// stream (and optional record type) at or after ts. ok is false if none found.
func (r *Reader) RecordIndexByTime(id StreamID, t RecordType, ts float64) (index int, ok bool) {
	cid := C.CString(id.String())
	defer C.free(unsafe.Pointer(cid))
	i := int64(C.govrs_reader_record_index_by_time(r.h, cid, C.int(t), C.double(ts)))
	if i < 0 {
		return 0, false
	}
	return int(i), true
}

// ReadRecord reads and decodes the record at the given global index.
func (r *Reader) ReadRecord(index int) (*Record, error) {
	var code C.int
	rec := C.govrs_reader_read_record(r.h, C.int64_t(index), &code)
	if rec == nil {
		return nil, fmt.Errorf("govrs: read record %d: %w", index, errorFromCode(int(code)))
	}
	defer C.govrs_record_free(rec)
	return buildRecord(rec), nil
}

// ReadRecordByTime reads the first record of the given stream (and optional
// record type) at or after ts.
func (r *Reader) ReadRecordByTime(id StreamID, t RecordType, ts float64) (*Record, error) {
	index, ok := r.RecordIndexByTime(id, t, ts)
	if !ok {
		return nil, fmt.Errorf("govrs: no record for stream %s at or after %g", id, ts)
	}
	return r.ReadRecord(index)
}

// Records iterates over all records in the file in index order. Iteration stops
// at the first read error, which is yielded with a nil record.
func (r *Reader) Records() iter.Seq2[*Record, error] {
	return func(yield func(*Record, error) bool) {
		n := r.NumRecords()
		for i := 0; i < n; i++ {
			rec, err := r.ReadRecord(i)
			if !yield(rec, err) || err != nil {
				return
			}
		}
	}
}

// Close releases the reader and the underlying file. It is safe to call
// multiple times.
func (r *Reader) Close() error {
	if r.h != nil {
		C.govrs_reader_close(r.h)
		r.h = nil
		runtime.SetFinalizer(r, nil)
	}
	return nil
}

// buildRecord converts a native decoded record into a Go Record.
func buildRecord(rec *C.govrs_record) *Record {
	var hdr struct {
		Index      int     `json:"index"`
		Timestamp  float64 `json:"timestamp"`
		StreamID   string  `json:"stream_id"`
		RecordType string  `json:"record_type"`
	}
	_ = json.Unmarshal([]byte(goStringFree(C.govrs_record_header_json(rec))), &hdr)

	out := &Record{
		Index:     hdr.Index,
		Timestamp: hdr.Timestamp,
		Type:      recordTypeFromString(hdr.RecordType),
	}
	out.StreamID, _ = ParseStreamID(hdr.StreamID)

	n := int(C.govrs_record_metadata_count(rec))
	for i := 0; i < n; i++ {
		raw := goStringFree(C.govrs_record_metadata_json(rec, C.int(i)))
		out.Metadata = append(out.Metadata, parseDataLayout(raw))
	}

	n = int(C.govrs_record_image_count(rec))
	for i := 0; i < n; i++ {
		var spec ImageSpec
		_ = json.Unmarshal([]byte(goStringFree(C.govrs_record_image_spec_json(rec, C.int(i)))), &spec)
		var length C.size_t
		ptr := C.govrs_record_image_data(rec, C.int(i), &length)
		out.Images = append(out.Images, ImageBlock{Spec: spec, Data: cBytes(ptr, length)})
	}

	n = int(C.govrs_record_audio_count(rec))
	for i := 0; i < n; i++ {
		var spec AudioSpec
		_ = json.Unmarshal([]byte(goStringFree(C.govrs_record_audio_spec_json(rec, C.int(i)))), &spec)
		var length C.size_t
		ptr := C.govrs_record_audio_data(rec, C.int(i), &length)
		out.Audio = append(out.Audio, AudioBlock{Spec: spec, Data: cBytes(ptr, length)})
	}

	n = int(C.govrs_record_custom_count(rec))
	for i := 0; i < n; i++ {
		var length C.size_t
		ptr := C.govrs_record_custom_data(rec, C.int(i), &length)
		out.Custom = append(out.Custom, cBytes(ptr, length))
	}
	return out
}

// cBytes copies a native buffer into a Go slice (nil for empty).
func cBytes(ptr *C.uint8_t, length C.size_t) []byte {
	if ptr == nil || length == 0 {
		return nil
	}
	return C.GoBytes(unsafe.Pointer(ptr), C.int(length))
}
