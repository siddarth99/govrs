/*
 * govrs C-ABI bridge to the VRS C++ library.
 *
 * This header is the only surface cgo sees. It is pure C: opaque handles plus
 * C primitives, NUL-terminated UTF-8 strings (often JSON), and (ptr,len) byte
 * buffers. The implementation in bridge_*.cpp uses the C++ vrs:: library.
 *
 * Ownership: any `char*` returned by this library is heap-allocated and must be
 * released by the caller with govrs_free_string. Byte buffers returned as
 * `const uint8_t*` point into memory owned by their parent handle (e.g. a
 * govrs_record) and stay valid until that handle is freed.
 */
#ifndef GOVRS_BRIDGE_H
#define GOVRS_BRIDGE_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

/* Record type codes, matching vrs::Record::Type (plus -1 for "any"). */
#define GOVRS_RECORD_ANY (-1)
#define GOVRS_RECORD_STATE 1
#define GOVRS_RECORD_CONFIGURATION 2
#define GOVRS_RECORD_DATA 3

/* -------------------------------------------------------------------------- */
/* Memory                                                                     */
/* -------------------------------------------------------------------------- */

/* Free a string previously returned by this library. */
void govrs_free_string(char* s);

/* Version string of the bridge. Caller owns the result. */
char* govrs_version(void);

/* Human-readable message for a vrs error code. Caller owns the result. */
char* govrs_error_message(int code);

/* -------------------------------------------------------------------------- */
/* Reader                                                                     */
/* -------------------------------------------------------------------------- */

typedef struct govrs_reader govrs_reader;
typedef struct govrs_record govrs_record;

/*
 * Open a VRS file. On success returns a non-NULL handle and sets *err_code to 0.
 * On failure returns NULL and *err_code is set to the non-zero vrs error code.
 */
govrs_reader* govrs_reader_open(const char* path, int* err_code);

/* Total number of records in the file, or -1 if the handle is NULL. */
int64_t govrs_reader_record_count(govrs_reader* r);

/* File-level tags as a JSON object {"name":"value", ...}. Caller owns result. */
char* govrs_reader_file_tags_json(govrs_reader* r);

/* All stream ids as a JSON array of numeric names, e.g. ["100-1","247-1"]. */
char* govrs_reader_streams_json(govrs_reader* r);

/* A stream's user tags as a JSON object, or "{}" if the stream is unknown. */
char* govrs_reader_stream_tags_json(govrs_reader* r, const char* stream_id);

/*
 * A stream's details as a JSON object: type id, instance id, name, type name,
 * flavor, serial number, and per-record-type counts. Empty object if unknown.
 */
char* govrs_reader_stream_info_json(govrs_reader* r, const char* stream_id);

/* Number of records for a stream and record type (use GOVRS_RECORD_ANY). */
int64_t govrs_reader_stream_record_count(govrs_reader* r, const char* stream_id, int record_type);

/* Timestamp of the first / last data record in the file (0 if none). */
double govrs_reader_first_data_time(govrs_reader* r);
double govrs_reader_last_data_time(govrs_reader* r);

/*
 * Lightweight record info (no payload decode) as JSON
 * {"index","timestamp","stream_id","record_type"}; NULL if index invalid.
 */
char* govrs_reader_record_info_json(govrs_reader* r, int64_t index);

/*
 * Find the index of the first record of a stream (and optional record type)
 * at or after a timestamp. Returns -1 if none. record_type may be
 * GOVRS_RECORD_ANY.
 */
int64_t
govrs_reader_record_index_by_time(govrs_reader* r, const char* stream_id, int record_type, double ts);

/*
 * Read and decode the record at the given global index. On success returns a
 * non-NULL govrs_record and sets *err_code to 0. The caller must free it with
 * govrs_record_free. On failure returns NULL with *err_code set.
 */
govrs_record* govrs_reader_read_record(govrs_reader* r, int64_t index, int* err_code);

/* Close and free a reader handle (NULL-safe). */
void govrs_reader_close(govrs_reader* r);

/* -------------------------------------------------------------------------- */
/* Decoded record accessors                                                   */
/* -------------------------------------------------------------------------- */

/* JSON header: {index,timestamp,stream_id,record_type,n_metadata,n_image,
 * n_audio,n_custom}. Caller owns result. */
char* govrs_record_header_json(govrs_record* rec);

int govrs_record_metadata_count(govrs_record* rec);
/* Metadata block i as JSON (see DataLayout::asJson). Caller owns result. */
char* govrs_record_metadata_json(govrs_record* rec, int i);

int govrs_record_image_count(govrs_record* rec);
char* govrs_record_image_spec_json(govrs_record* rec, int i);
/* Image block i bytes (as stored, no conversion). Valid until rec is freed. */
const uint8_t* govrs_record_image_data(govrs_record* rec, int i, size_t* out_len);

int govrs_record_audio_count(govrs_record* rec);
char* govrs_record_audio_spec_json(govrs_record* rec, int i);
const uint8_t* govrs_record_audio_data(govrs_record* rec, int i, size_t* out_len);

int govrs_record_custom_count(govrs_record* rec);
const uint8_t* govrs_record_custom_data(govrs_record* rec, int i, size_t* out_len);

/* Free a decoded record handle (NULL-safe). */
void govrs_record_free(govrs_record* rec);

/* -------------------------------------------------------------------------- */
/* Writer                                                                     */
/* -------------------------------------------------------------------------- */

typedef struct govrs_writer govrs_writer;
typedef struct govrs_stream govrs_stream;

/* Metadata field type codes (must match writer.go). */
#define GOVRS_FIELD_DOUBLE 0
#define GOVRS_FIELD_FLOAT 1
#define GOVRS_FIELD_INT32 2
#define GOVRS_FIELD_INT64 3
#define GOVRS_FIELD_UINT32 4
#define GOVRS_FIELD_UINT64 5
#define GOVRS_FIELD_STRING 6
#define GOVRS_FIELD_DOUBLE_ARRAY 7
#define GOVRS_FIELD_INT32_ARRAY 8

/* Create a new writer. Free with govrs_writer_free. */
govrs_writer* govrs_writer_new(void);

/* Set a file-level tag. Call before writing. */
void govrs_writer_set_tag(govrs_writer* w, const char* name, const char* value);

/* Create a stream (recordable) of the given type id with an optional flavor.
 * The returned handle is owned by the writer; do not free it separately. */
govrs_stream* govrs_writer_create_stream(govrs_writer* w, int type_id, const char* flavor);

/* Define a record format for a record type. Call begin, then add_field per
 * field (in order), optionally set_has_image, then end. Returns 0 on success. */
int govrs_stream_begin_format(govrs_stream* s, int record_type, uint32_t version);
int govrs_stream_add_field(
    govrs_stream* s,
    int record_type,
    const char* name,
    int field_type,
    size_t array_size);
void govrs_stream_set_has_image(govrs_stream* s, int record_type);
int govrs_stream_end_format(govrs_stream* s, int record_type);

void govrs_stream_set_tag(govrs_stream* s, const char* name, const char* value);
void govrs_stream_set_compression(govrs_stream* s, int preset);
/* Numeric stream id ("<type>-<instance>"). Caller owns the result. */
char* govrs_stream_id(govrs_stream* s);

/* Stage a field value for the next record of record_type. Returns 0 if a
 * matching field was found and set, non-zero otherwise. */
int govrs_stream_stage_double(govrs_stream* s, int record_type, const char* name, double v);
int govrs_stream_stage_int(govrs_stream* s, int record_type, const char* name, int64_t v);
int govrs_stream_stage_string(govrs_stream* s, int record_type, const char* name, const char* v);
int govrs_stream_stage_double_array(
    govrs_stream* s,
    int record_type,
    const char* name,
    const double* v,
    size_t n);
int govrs_stream_stage_int32_array(
    govrs_stream* s,
    int record_type,
    const char* name,
    const int32_t* v,
    size_t n);

/* Create a record at timestamp ts from the currently staged field values, plus
 * an optional trailing image content block. Returns 0 on success. */
int govrs_stream_create_record(
    govrs_stream* s,
    int record_type,
    double ts,
    const uint8_t* image_data,
    size_t image_len);

/* Write all created records to a file and close it. Returns a vrs status code. */
int govrs_writer_write_to_file(govrs_writer* w, const char* path);

/* Free the writer and all its streams (NULL-safe). */
void govrs_writer_free(govrs_writer* w);

#ifdef __cplusplus
} /* extern "C" */
#endif

#endif /* GOVRS_BRIDGE_H */
