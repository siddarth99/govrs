package govrs

import (
	"fmt"
	"strconv"
	"strings"
)

// RecordableTypeID identifies the class/type of a stream's recordable (device,
// algorithm, etc.). It mirrors vrs::RecordableTypeId.
type RecordableTypeID uint16

// StreamID uniquely identifies a stream within a VRS file: a recordable type
// plus an instance number. Its canonical string form is "<typeID>-<instanceID>"
// (e.g. "1201-1").
type StreamID struct {
	TypeID     RecordableTypeID
	InstanceID uint16
}

// String returns the canonical "<typeID>-<instanceID>" form.
func (s StreamID) String() string {
	return fmt.Sprintf("%d-%d", s.TypeID, s.InstanceID)
}

// ParseStreamID parses the canonical "<typeID>-<instanceID>" form.
func ParseStreamID(s string) (StreamID, error) {
	dash := strings.LastIndexByte(s, '-')
	if dash <= 0 || dash == len(s)-1 {
		return StreamID{}, fmt.Errorf("govrs: invalid stream id %q", s)
	}
	typeID, err := strconv.ParseUint(s[:dash], 10, 16)
	if err != nil {
		return StreamID{}, fmt.Errorf("govrs: invalid stream id %q: %w", s, err)
	}
	instID, err := strconv.ParseUint(s[dash+1:], 10, 16)
	if err != nil {
		return StreamID{}, fmt.Errorf("govrs: invalid stream id %q: %w", s, err)
	}
	return StreamID{TypeID: RecordableTypeID(typeID), InstanceID: uint16(instID)}, nil
}

// RecordType is the type of a VRS record. The numeric values match
// vrs::Record::Type.
type RecordType int

const (
	// RecordTypeAny matches any record type in lookups.
	RecordTypeAny RecordType = -1
	// RecordTypeState is a device/algorithm state snapshot.
	RecordTypeState RecordType = 1
	// RecordTypeConfiguration describes how a device/algorithm is configured.
	RecordTypeConfiguration RecordType = 2
	// RecordTypeData carries the actual sensor/algorithm data.
	RecordTypeData RecordType = 3
)

// String returns the lowercase name ("state", "configuration", "data", "any").
func (t RecordType) String() string {
	switch t {
	case RecordTypeAny:
		return "any"
	case RecordTypeState:
		return "state"
	case RecordTypeConfiguration:
		return "configuration"
	case RecordTypeData:
		return "data"
	default:
		return "undefined"
	}
}

func recordTypeFromString(s string) RecordType {
	switch s {
	case "state":
		return RecordTypeState
	case "configuration":
		return RecordTypeConfiguration
	case "data":
		return RecordTypeData
	default:
		return RecordTypeAny
	}
}

// StreamInfo describes a stream's identity and record counts.
type StreamInfo struct {
	StreamID           StreamID
	Name               string `json:"name"`
	TypeName           string `json:"type_name"`
	Flavor             string `json:"flavor"`
	SerialNumber       string `json:"serial_number"`
	ConfigurationCount int    `json:"configuration_count"`
	StateCount         int    `json:"state_count"`
	DataCount          int    `json:"data_count"`
}

// ImageSpec describes the format of an image content block.
type ImageSpec struct {
	ImageFormat   string `json:"image_format"`
	PixelFormat   string `json:"pixel_format"`
	Width         uint32 `json:"width"`
	Height        uint32 `json:"height"`
	Stride        uint32 `json:"stride"`
	BytesPerPixel int    `json:"bytes_per_pixel"`
	CodecName     string `json:"codec_name,omitempty"`
	CodecQuality  int    `json:"codec_quality,omitempty"`
}

// AudioSpec describes the format of an audio content block.
type AudioSpec struct {
	AudioFormat   string `json:"audio_format"`
	SampleFormat  string `json:"sample_format"`
	ChannelCount  int    `json:"channel_count"`
	SampleRate    uint32 `json:"sample_rate"`
	SampleCount   uint32 `json:"sample_count"`
	BitsPerSample int    `json:"bits_per_sample"`
}

// ImageBlock is one image content block: its spec plus the bytes as stored in
// the file (no decoding/conversion is applied).
type ImageBlock struct {
	Spec ImageSpec
	Data []byte
}

// AudioBlock is one audio content block: its spec plus the stored bytes.
type AudioBlock struct {
	Spec AudioSpec
	Data []byte
}

// Record is a decoded VRS record with its content blocks.
type Record struct {
	Index     int
	Timestamp float64
	StreamID  StreamID
	Type      RecordType
	// Metadata holds one map of field name -> value per DataLayout block.
	Metadata []map[string]any
	Images   []ImageBlock
	Audio    []AudioBlock
	Custom   [][]byte
}
