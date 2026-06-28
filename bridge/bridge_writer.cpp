/*
 * govrs C-ABI bridge: writer implementation.
 *
 * Wraps vrs::RecordFileWriter and, per stream, a Recordable that owns a
 * ManualDataLayout built field-by-field at runtime. Field values are staged via
 * typed setters, then createRecord serializes the layout (plus an optional raw
 * image content block) into a record.
 */
#include "bridge.h"
#include "bridge_util.h"

#include <cstdint>
#include <map>
#include <memory>
#include <string>
#include <utility>
#include <vector>

#include <vrs/Compressor.h>
#include <vrs/DataLayout.h>
#include <vrs/DataPieceString.h>
#include <vrs/DataPieceValue.h>
#include <vrs/DataPieceVector.h>
#include <vrs/DataPieces.h>
#include <vrs/DataSource.h>
#include <vrs/Record.h>
#include <vrs/RecordFileWriter.h>
#include <vrs/RecordFormat.h>
#include <vrs/Recordable.h>
#include <vrs/StreamId.h>

using namespace govrs_bridge;
using vrs::ContentBlock;
using vrs::DataLayout;
using vrs::DataPiece;
using vrs::DataPieceString;
using vrs::DataPieceValue;
using vrs::DataPieceVector;
using vrs::DataSource;
using vrs::DataSourceChunk;
using vrs::ImageFormat;
using vrs::ManualDataLayout;
using vrs::Record;
using vrs::RecordableTypeId;
using vrs::RecordFormat;

namespace {

struct Field {
  int type = 0;
  DataPiece* piece = nullptr;
};

struct StreamFormat {
  std::unique_ptr<ManualDataLayout> layout;
  std::map<std::string, Field> fields;
  uint32_t version = 1;
  bool hasImage = false;
  bool finalized = false;
};

int recordTypeIndex(int code) {
  // STATE=1, CONFIGURATION=2, DATA=3 -> 0,1,2
  if (code < 1 || code > 3) {
    return -1;
  }
  return code - 1;
}

std::unique_ptr<DataPiece> makePiece(const std::string& name, int fieldType) {
  switch (fieldType) {
    case GOVRS_FIELD_DOUBLE:
      return std::make_unique<DataPieceValue<double>>(name);
    case GOVRS_FIELD_FLOAT:
      return std::make_unique<DataPieceValue<float>>(name);
    case GOVRS_FIELD_INT32:
      return std::make_unique<DataPieceValue<int32_t>>(name);
    case GOVRS_FIELD_INT64:
      return std::make_unique<DataPieceValue<int64_t>>(name);
    case GOVRS_FIELD_UINT32:
      return std::make_unique<DataPieceValue<uint32_t>>(name);
    case GOVRS_FIELD_UINT64:
      return std::make_unique<DataPieceValue<uint64_t>>(name);
    case GOVRS_FIELD_STRING:
      return std::make_unique<DataPieceString>(name);
    case GOVRS_FIELD_DOUBLE_ARRAY:
      return std::make_unique<DataPieceVector<double>>(name);
    case GOVRS_FIELD_INT32_ARRAY:
      return std::make_unique<DataPieceVector<int32_t>>(name);
    default:
      return nullptr;
  }
}

// Set a numeric value on any scalar field, converting as needed.
bool setNumeric(const Field& f, double v) {
  switch (f.type) {
    case GOVRS_FIELD_DOUBLE:
      return static_cast<DataPieceValue<double>*>(f.piece)->set(v);
    case GOVRS_FIELD_FLOAT:
      return static_cast<DataPieceValue<float>*>(f.piece)->set(static_cast<float>(v));
    case GOVRS_FIELD_INT32:
      return static_cast<DataPieceValue<int32_t>*>(f.piece)->set(static_cast<int32_t>(v));
    case GOVRS_FIELD_INT64:
      return static_cast<DataPieceValue<int64_t>*>(f.piece)->set(static_cast<int64_t>(v));
    case GOVRS_FIELD_UINT32:
      return static_cast<DataPieceValue<uint32_t>*>(f.piece)->set(static_cast<uint32_t>(v));
    case GOVRS_FIELD_UINT64:
      return static_cast<DataPieceValue<uint64_t>*>(f.piece)->set(static_cast<uint64_t>(v));
    default:
      return false;
  }
}

class GoRecordable : public vrs::Recordable {
 public:
  GoRecordable(RecordableTypeId typeId, const std::string& flavor)
      : Recordable(typeId, flavor) {}

  // User manages records explicitly; nothing is auto-created.
  const Record* createConfigurationRecord() override {
    return nullptr;
  }
  const Record* createStateRecord() override {
    return nullptr;
  }

  StreamFormat* format(int code) {
    int idx = recordTypeIndex(code);
    return idx < 0 ? nullptr : &formats_[idx];
  }

  // Public wrapper so the C functions can create records (createRecord is
  // protected on Recordable).
  const Record*
  makeRecord(int code, double ts, const uint8_t* image, size_t imageLen) {
    StreamFormat* f = format(code);
    if (f == nullptr || !f->finalized) {
      return nullptr;
    }
    Record::Type rt = recordTypeFromCode(code);
    if (image != nullptr && imageLen > 0 && f->hasImage) {
      DataSource src(*f->layout, DataSourceChunk(image, imageLen));
      return createRecord(ts, rt, f->version, src);
    }
    DataSource src(*f->layout);
    return createRecord(ts, rt, f->version, src);
  }

 private:
  StreamFormat formats_[3];
};

GoRecordable* asRecordable(govrs_stream* s) {
  return reinterpret_cast<GoRecordable*>(s);
}

} // namespace

struct govrs_writer {
  vrs::RecordFileWriter writer;
  std::vector<std::unique_ptr<GoRecordable>> streams;
};

extern "C" {

govrs_writer* govrs_writer_new(void) {
  return new govrs_writer();
}

void govrs_writer_set_tag(govrs_writer* w, const char* name, const char* value) {
  w->writer.setTag(name != nullptr ? name : "", value != nullptr ? value : "");
}

govrs_stream* govrs_writer_create_stream(govrs_writer* w, int type_id, const char* flavor) {
  auto rec = std::make_unique<GoRecordable>(
      static_cast<RecordableTypeId>(type_id), flavor != nullptr ? std::string(flavor) : std::string());
  rec->setRecordableIsActive(true);
  GoRecordable* p = rec.get();
  w->writer.addRecordable(p);
  w->streams.push_back(std::move(rec));
  return reinterpret_cast<govrs_stream*>(p);
}

int govrs_stream_begin_format(govrs_stream* s, int record_type, uint32_t version) {
  StreamFormat* f = asRecordable(s)->format(record_type);
  if (f == nullptr) {
    return -1;
  }
  f->layout = std::make_unique<ManualDataLayout>();
  f->fields.clear();
  f->version = version;
  f->hasImage = false;
  f->finalized = false;
  return 0;
}

int govrs_stream_add_field(
    govrs_stream* s,
    int record_type,
    const char* name,
    int field_type,
    size_t /* array_size */) {
  StreamFormat* f = asRecordable(s)->format(record_type);
  if (f == nullptr || !f->layout || name == nullptr) {
    return -1;
  }
  std::unique_ptr<DataPiece> piece = makePiece(name, field_type);
  if (!piece) {
    return -1;
  }
  DataPiece* raw = f->layout->add(std::move(piece));
  f->fields[std::string(name)] = Field{field_type, raw};
  return 0;
}

void govrs_stream_set_has_image(govrs_stream* s, int record_type) {
  StreamFormat* f = asRecordable(s)->format(record_type);
  if (f != nullptr) {
    f->hasImage = true;
  }
}

int govrs_stream_end_format(govrs_stream* s, int record_type) {
  GoRecordable* rec = asRecordable(s);
  StreamFormat* f = rec->format(record_type);
  if (f == nullptr || !f->layout) {
    return -1;
  }
  f->layout->endLayout();
  RecordFormat rf(f->layout->getContentBlock());
  if (f->hasImage) {
    rf = rf + ContentBlock(ImageFormat::RAW);
  }
  rec->addRecordFormat(
      recordTypeFromCode(record_type), f->version, rf, {f->layout.get()});
  f->finalized = true;
  return 0;
}

void govrs_stream_set_tag(govrs_stream* s, const char* name, const char* value) {
  asRecordable(s)->setTag(name != nullptr ? name : "", value != nullptr ? value : "");
}

void govrs_stream_set_compression(govrs_stream* s, int preset) {
  asRecordable(s)->setCompression(static_cast<vrs::CompressionPreset>(preset));
}

char* govrs_stream_id(govrs_stream* s) {
  return dupString(asRecordable(s)->getStreamId().getNumericName());
}

static Field* findField(govrs_stream* s, int record_type, const char* name) {
  StreamFormat* f = asRecordable(s)->format(record_type);
  if (f == nullptr || name == nullptr) {
    return nullptr;
  }
  auto it = f->fields.find(std::string(name));
  return it == f->fields.end() ? nullptr : &it->second;
}

int govrs_stream_stage_double(govrs_stream* s, int record_type, const char* name, double v) {
  Field* f = findField(s, record_type, name);
  if (f == nullptr) {
    return -1;
  }
  return setNumeric(*f, v) ? 0 : -1;
}

int govrs_stream_stage_int(govrs_stream* s, int record_type, const char* name, int64_t v) {
  Field* f = findField(s, record_type, name);
  if (f == nullptr) {
    return -1;
  }
  return setNumeric(*f, static_cast<double>(v)) ? 0 : -1;
}

int govrs_stream_stage_string(govrs_stream* s, int record_type, const char* name, const char* v) {
  Field* f = findField(s, record_type, name);
  if (f == nullptr || f->type != GOVRS_FIELD_STRING) {
    return -1;
  }
  static_cast<DataPieceString*>(f->piece)->stage(std::string(v != nullptr ? v : ""));
  return 0;
}

int govrs_stream_stage_double_array(
    govrs_stream* s,
    int record_type,
    const char* name,
    const double* v,
    size_t n) {
  Field* f = findField(s, record_type, name);
  if (f == nullptr || f->type != GOVRS_FIELD_DOUBLE_ARRAY) {
    return -1;
  }
  static_cast<DataPieceVector<double>*>(f->piece)->stage(std::vector<double>(v, v + n));
  return 0;
}

int govrs_stream_stage_int32_array(
    govrs_stream* s,
    int record_type,
    const char* name,
    const int32_t* v,
    size_t n) {
  Field* f = findField(s, record_type, name);
  if (f == nullptr || f->type != GOVRS_FIELD_INT32_ARRAY) {
    return -1;
  }
  static_cast<DataPieceVector<int32_t>*>(f->piece)->stage(std::vector<int32_t>(v, v + n));
  return 0;
}

int govrs_stream_create_record(
    govrs_stream* s,
    int record_type,
    double ts,
    const uint8_t* image_data,
    size_t image_len) {
  const Record* rec = asRecordable(s)->makeRecord(record_type, ts, image_data, image_len);
  return rec != nullptr ? 0 : -1;
}

int govrs_writer_write_to_file(govrs_writer* w, const char* path) {
  return w->writer.writeToFile(std::string(path != nullptr ? path : ""));
}

void govrs_writer_free(govrs_writer* w) {
  delete w;
}

} // extern "C"
