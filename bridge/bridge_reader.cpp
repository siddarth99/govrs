/*
 * govrs C-ABI bridge: reader implementation.
 *
 * Wraps vrs::RecordFileReader plus a RecordFormatStreamPlayer that decodes a
 * record's content blocks (metadata / image / audio / custom) into an opaque
 * govrs_record the Go side reads via accessor functions.
 */
#include "bridge.h"
#include "bridge_util.h"

#include <cstdint>
#include <set>
#include <string>
#include <vector>

#include <vrs/DataLayout.h>
#include <vrs/ErrorCode.h>
#include <vrs/RecordFileReader.h>
#include <vrs/RecordFormat.h>
#include <vrs/RecordFormatStreamPlayer.h>
#include <vrs/StreamId.h>

using namespace govrs_bridge;
using vrs::ContentBlock;
using vrs::CurrentRecord;
using vrs::DataLayout;
using vrs::Record;
using vrs::RecordFileReader;
using vrs::StreamId;

namespace {

struct Block {
  std::string specJson; // image/audio spec JSON, or custom block format string
  std::vector<uint8_t> data;
};

std::string dataLayoutToJson(DataLayout& dl) {
  vrs::JsonFormatProfileSpec spec;
  spec.value = true;
  spec.name = true;
  spec.type = true;
  spec.shortType = true;
  spec.index = false;
  spec.defaults = false;
  spec.tags = false;
  spec.properties = false;
  spec.required = false;
  return dl.asJson(spec);
}

std::string imageSpecToJson(const vrs::ImageContentBlockSpec& s) {
  std::string o = "{";
  o += "\"image_format\":";
  appendJsonString(o, s.getImageFormatAsString());
  o += ",\"pixel_format\":";
  appendJsonString(o, s.getPixelFormatAsString());
  o += ",\"width\":" + std::to_string(s.getWidth());
  o += ",\"height\":" + std::to_string(s.getHeight());
  o += ",\"stride\":" + std::to_string(s.getStride());
  o += ",\"bytes_per_pixel\":" + std::to_string(s.getBytesPerPixel());
  if (!s.getCodecName().empty()) {
    o += ",\"codec_name\":";
    appendJsonString(o, s.getCodecName());
    o += ",\"codec_quality\":" + std::to_string(static_cast<int>(s.getCodecQuality()));
  }
  o += "}";
  return o;
}

std::string audioSpecToJson(const vrs::AudioContentBlockSpec& s) {
  std::string o = "{";
  o += "\"audio_format\":";
  appendJsonString(o, vrs::toString(s.getAudioFormat()));
  o += ",\"sample_format\":";
  appendJsonString(o, s.getSampleFormatAsString());
  o += ",\"channel_count\":" + std::to_string(static_cast<int>(s.getChannelCount()));
  o += ",\"sample_rate\":" + std::to_string(s.getSampleRate());
  o += ",\"sample_count\":" + std::to_string(s.getSampleCount());
  o += ",\"bits_per_sample\":" + std::to_string(static_cast<int>(s.getBitsPerSample()));
  o += "}";
  return o;
}

} // namespace

// Decoded record: created by govrs_reader_read_record, freed by govrs_record_free.
struct govrs_record {
  int64_t index{};
  double timestamp{};
  std::string streamId;
  std::string recordType;
  std::vector<std::string> metadata; // one JSON string per DataLayout block
  std::vector<Block> images;
  std::vector<Block> audios;
  std::vector<Block> customs;
};

namespace {

class GoStreamPlayer : public vrs::RecordFormatStreamPlayer {
 public:
  govrs_record* out_ = nullptr;

  bool onDataLayoutRead(const CurrentRecord&, size_t, DataLayout& dl) override {
    if (out_ != nullptr) {
      out_->metadata.push_back(dataLayoutToJson(dl));
    }
    return true;
  }

  bool onImageRead(const CurrentRecord& r, size_t, const ContentBlock& cb) override {
    if (out_ != nullptr) {
      readBlock(out_->images, r, cb, imageSpecToJson(cb.image()));
    }
    return true;
  }

  bool onAudioRead(const CurrentRecord& r, size_t, const ContentBlock& cb) override {
    if (out_ != nullptr) {
      readBlock(out_->audios, r, cb, audioSpecToJson(cb.audio()));
    }
    return true;
  }

  bool onCustomBlockRead(const CurrentRecord& r, size_t, const ContentBlock& cb) override {
    if (out_ != nullptr) {
      readBlock(out_->customs, r, cb, cb.getCustomContentBlockFormat());
    }
    return true;
  }

 private:
  static void
  readBlock(std::vector<Block>& v, const CurrentRecord& r, const ContentBlock& cb, std::string spec) {
    Block b;
    b.specJson = std::move(spec);
    size_t size = cb.getBlockSize();
    if (size == ContentBlock::kSizeUnknown) {
      size = r.reader->getUnreadBytes();
    }
    if (size > 0) {
      b.data.resize(size);
      r.reader->read(b.data.data(), size);
    }
    v.push_back(std::move(b));
  }
};

} // namespace

struct govrs_reader {
  RecordFileReader reader;
  GoStreamPlayer player;
  std::set<StreamId> configRead;
};

namespace {

StreamId parseStreamId(const char* s) {
  return StreamId::fromNumericName(s != nullptr ? std::string(s) : std::string());
}

void appendTagsObject(std::string& o, const std::map<std::string, std::string>& tags) {
  o += "{";
  bool first = true;
  for (const auto& kv : tags) {
    if (!first) {
      o += ",";
    }
    first = false;
    appendJsonString(o, kv.first);
    o += ":";
    appendJsonString(o, kv.second);
  }
  o += "}";
}

const Block* nthBlock(const std::vector<Block>& v, int i) {
  if (i < 0 || static_cast<size_t>(i) >= v.size()) {
    return nullptr;
  }
  return &v[static_cast<size_t>(i)];
}

const uint8_t* blockData(const std::vector<Block>& v, int i, size_t* outLen) {
  const Block* b = nthBlock(v, i);
  if (b == nullptr) {
    if (outLen != nullptr) {
      *outLen = 0;
    }
    return nullptr;
  }
  if (outLen != nullptr) {
    *outLen = b->data.size();
  }
  return b->data.data();
}

} // namespace

extern "C" {

void govrs_free_string(char* s) {
  free(s);
}

char* govrs_version(void) {
  return dupString("govrs bridge 0.1.0");
}

char* govrs_error_message(int code) {
  return dupString(vrs::errorCodeToMessage(code));
}

govrs_reader* govrs_reader_open(const char* path, int* err_code) {
  auto* r = new govrs_reader();
  int code = r->reader.openFile(std::string(path != nullptr ? path : ""));
  if (err_code != nullptr) {
    *err_code = code;
  }
  if (code != 0) {
    delete r;
    return nullptr;
  }
  for (auto id : r->reader.getStreams()) {
    r->reader.setStreamPlayer(id, &r->player);
  }
  return r;
}

int64_t govrs_reader_record_count(govrs_reader* r) {
  if (r == nullptr) {
    return -1;
  }
  return static_cast<int64_t>(r->reader.getRecordCount());
}

char* govrs_reader_file_tags_json(govrs_reader* r) {
  std::string o;
  appendTagsObject(o, r->reader.getTags());
  return dupString(o);
}

char* govrs_reader_streams_json(govrs_reader* r) {
  std::string o = "[";
  bool first = true;
  for (auto id : r->reader.getStreams()) {
    if (!first) {
      o += ",";
    }
    first = false;
    appendJsonString(o, id.getNumericName());
  }
  o += "]";
  return dupString(o);
}

char* govrs_reader_stream_tags_json(govrs_reader* r, const char* stream_id) {
  StreamId id = parseStreamId(stream_id);
  std::string o;
  appendTagsObject(o, r->reader.getTags(id).user);
  return dupString(o);
}

char* govrs_reader_stream_info_json(govrs_reader* r, const char* stream_id) {
  StreamId id = parseStreamId(stream_id);
  std::string o = "{";
  o += "\"type_id\":" + std::to_string(static_cast<int>(id.getTypeId()));
  o += ",\"instance_id\":" + std::to_string(static_cast<int>(id.getInstanceId()));
  o += ",\"name\":";
  appendJsonString(o, id.getName());
  o += ",\"type_name\":";
  appendJsonString(o, id.getTypeName());
  o += ",\"flavor\":";
  appendJsonString(o, r->reader.getFlavor(id));
  o += ",\"serial_number\":";
  appendJsonString(o, r->reader.getSerialNumber(id));
  o += ",\"configuration_count\":" +
      std::to_string(r->reader.getRecordCount(id, Record::Type::CONFIGURATION));
  o += ",\"state_count\":" + std::to_string(r->reader.getRecordCount(id, Record::Type::STATE));
  o += ",\"data_count\":" + std::to_string(r->reader.getRecordCount(id, Record::Type::DATA));
  o += "}";
  return dupString(o);
}

int64_t govrs_reader_stream_record_count(govrs_reader* r, const char* stream_id, int record_type) {
  StreamId id = parseStreamId(stream_id);
  if (record_type == GOVRS_RECORD_ANY) {
    return static_cast<int64_t>(r->reader.getRecordCount(id));
  }
  return static_cast<int64_t>(r->reader.getRecordCount(id, recordTypeFromCode(record_type)));
}

double govrs_reader_first_data_time(govrs_reader* r) {
  return r->reader.getFirstDataRecordTime();
}

double govrs_reader_last_data_time(govrs_reader* r) {
  return r->reader.getLastDataRecordTime();
}

char* govrs_reader_record_info_json(govrs_reader* r, int64_t index) {
  const vrs::IndexRecord::RecordInfo* info = r->reader.getRecord(static_cast<uint32_t>(index));
  if (info == nullptr) {
    return nullptr;
  }
  std::string o = "{";
  o += "\"index\":" + std::to_string(index);
  o += ",\"timestamp\":" + std::to_string(info->timestamp);
  o += ",\"stream_id\":";
  appendJsonString(o, info->streamId.getNumericName());
  o += ",\"record_type\":";
  appendJsonString(o, recordTypeName(info->recordType));
  o += "}";
  return dupString(o);
}

int64_t govrs_reader_record_index_by_time(
    govrs_reader* r,
    const char* stream_id,
    int record_type,
    double ts) {
  StreamId id = parseStreamId(stream_id);
  const vrs::IndexRecord::RecordInfo* info = nullptr;
  if (record_type == GOVRS_RECORD_ANY) {
    info = r->reader.getRecordByTime(id, ts);
  } else {
    info = r->reader.getRecordByTime(id, recordTypeFromCode(record_type), ts);
  }
  if (info == nullptr) {
    return -1;
  }
  return static_cast<int64_t>(r->reader.getRecordIndex(info));
}

govrs_record* govrs_reader_read_record(govrs_reader* r, int64_t index, int* err_code) {
  const vrs::IndexRecord::RecordInfo* info = r->reader.getRecord(static_cast<uint32_t>(index));
  if (info == nullptr) {
    if (err_code != nullptr) {
      *err_code = vrs::INDEX_RECORD_ERROR;
    }
    return nullptr;
  }

  // For data records, make sure the stream's first configuration record has been
  // read once, so image/audio block specs can be resolved.
  if (info->recordType == Record::Type::DATA && r->configRead.count(info->streamId) == 0) {
    govrs_record scratch;
    r->player.out_ = &scratch;
    r->reader.readFirstConfigurationRecord(info->streamId, &r->player);
    r->configRead.insert(info->streamId);
  }

  auto* rec = new govrs_record();
  rec->index = index;
  rec->timestamp = info->timestamp;
  rec->streamId = info->streamId.getNumericName();
  rec->recordType = recordTypeName(info->recordType);

  r->player.out_ = rec;
  int code = r->reader.readRecord(*info);
  r->player.out_ = nullptr;

  if (code != 0) {
    if (err_code != nullptr) {
      *err_code = code;
    }
    delete rec;
    return nullptr;
  }
  if (err_code != nullptr) {
    *err_code = 0;
  }
  return rec;
}

void govrs_reader_close(govrs_reader* r) {
  delete r; // RecordFileReader's destructor closes the file.
}

/* ----- decoded record accessors ----- */

char* govrs_record_header_json(govrs_record* rec) {
  std::string o = "{";
  o += "\"index\":" + std::to_string(rec->index);
  o += ",\"timestamp\":" + std::to_string(rec->timestamp);
  o += ",\"stream_id\":";
  appendJsonString(o, rec->streamId);
  o += ",\"record_type\":";
  appendJsonString(o, rec->recordType);
  o += ",\"n_metadata\":" + std::to_string(rec->metadata.size());
  o += ",\"n_image\":" + std::to_string(rec->images.size());
  o += ",\"n_audio\":" + std::to_string(rec->audios.size());
  o += ",\"n_custom\":" + std::to_string(rec->customs.size());
  o += "}";
  return dupString(o);
}

int govrs_record_metadata_count(govrs_record* rec) {
  return static_cast<int>(rec->metadata.size());
}

char* govrs_record_metadata_json(govrs_record* rec, int i) {
  if (i < 0 || static_cast<size_t>(i) >= rec->metadata.size()) {
    return nullptr;
  }
  return dupString(rec->metadata[static_cast<size_t>(i)]);
}

int govrs_record_image_count(govrs_record* rec) {
  return static_cast<int>(rec->images.size());
}

char* govrs_record_image_spec_json(govrs_record* rec, int i) {
  const Block* b = nthBlock(rec->images, i);
  return b != nullptr ? dupString(b->specJson) : nullptr;
}

const uint8_t* govrs_record_image_data(govrs_record* rec, int i, size_t* out_len) {
  return blockData(rec->images, i, out_len);
}

int govrs_record_audio_count(govrs_record* rec) {
  return static_cast<int>(rec->audios.size());
}

char* govrs_record_audio_spec_json(govrs_record* rec, int i) {
  const Block* b = nthBlock(rec->audios, i);
  return b != nullptr ? dupString(b->specJson) : nullptr;
}

const uint8_t* govrs_record_audio_data(govrs_record* rec, int i, size_t* out_len) {
  return blockData(rec->audios, i, out_len);
}

int govrs_record_custom_count(govrs_record* rec) {
  return static_cast<int>(rec->customs.size());
}

const uint8_t* govrs_record_custom_data(govrs_record* rec, int i, size_t* out_len) {
  return blockData(rec->customs, i, out_len);
}

void govrs_record_free(govrs_record* rec) {
  delete rec;
}

} // extern "C"
