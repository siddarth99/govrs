# govrs

A Go interface for [VRS](https://github.com/facebookresearch/vrs), Meta's file
format for recording and replaying time-sorted streams of sensor data (cameras,
IMU, audio, etc.) used by Quest and Project Aria.

`govrs` lets Go programs **read and write** `.vrs` files. Like
[`pyvrs`](https://github.com/facebookresearch/pyvrs) (which wraps VRS for Python
via pybind11), `govrs` wraps the same C++ `vrs` library through a thin C-ABI
bridge, called from Go via cgo. This reuses VRS's battle-tested format parsing,
lz4/zstd (de)compression, and image handling, so files are byte-compatible with
the C++ tools and `pyvrs`.

```
┌──────────┐   cgo    ┌──────────────────┐  links   ┌─────────────────┐
│  Go API  │ ───────▶ │ libgovrs_bridge  │ ───────▶ │ libvrs (C++17)  │
│ govrs.*  │          │ (C ABI, ./bridge)│  static  │ + lz4/zstd/...  │
└──────────┘          └──────────────────┘          └─────────────────┘
```

## Status

Implemented and round-trip tested:

- **Reader**: file/stream tags, stream discovery & info, record counts,
  read-by-index and read-by-time, an `iter.Seq2` record iterator, and decoding
  of metadata (as `map[string]any`), image blocks (spec + stored bytes), audio
  blocks (spec + bytes), and custom blocks.
- **Writer**: file/stream tags, streams with runtime-defined metadata layouts
  (scalars, strings, numeric arrays), per-stream compression, and raw image
  content blocks.

Not yet implemented (good next steps): image decode/convert to pixel buffers
(currently images are returned as stored, e.g. raw/jpg/png/video bytes),
multi-file readers, and H.265/XPRS decoding.

## Requirements

Building `govrs` requires a C++17 toolchain and the VRS dependencies, because
cgo links the native bridge. First cut targets **macOS and Linux**.

```bash
make deps   # Homebrew: boost fmt lz4 zstd xxhash rapidjson libpng jpeg-turbo ninja (+ eigen)
make bridge # builds libvrs from ../vrs and the cgo bridge shared library
make test   # CGO build + run Go tests
```

`make bridge` runs `make libvrs`, which builds the VRS C++ library from
`$(VRS_SRC)` (default `../vrs`) and installs it under `third_party/vrs-install`.
Override the VRS source location with `make VRS_SRC=/path/to/vrs bridge`.

> Note: VRS unconditionally fetches and builds Facebook Ocean (an image library)
> during its CMake configure, which requires Eigen — `make deps` installs it.

Once the bridge is built, normal `go` commands work (cgo flags and an rpath to
`bridge/build` are set in `cgo.go`).

## Reading

```go
r, err := govrs.Open("recording.vrs")
if err != nil {
    log.Fatal(err)
}
defer r.Close()

fmt.Println("file tags:", r.FileTags())
for _, id := range r.Streams() {
    info, _ := r.StreamInfo(id)
    fmt.Printf("%s %s flavor=%q data=%d\n", id, info.TypeName, info.Flavor, info.DataCount)
}

for rec, err := range r.Records() {
    if err != nil {
        log.Fatal(err)
    }
    if rec.Type == govrs.RecordTypeData {
        for _, md := range rec.Metadata {
            fmt.Println(rec.StreamID, rec.Timestamp, md)
        }
        for _, img := range rec.Images {
            fmt.Printf("image %dx%d %s (%d bytes)\n",
                img.Spec.Width, img.Spec.Height, img.Spec.PixelFormat, len(img.Data))
        }
    }
}
```

## Writing

```go
w := govrs.NewWriter()
defer w.Close()
w.SetTag("creator", "my-app")

s := w.CreateStream(240 /* SensorRecordableClass */, "my-app/imu")
s.SetCompression(govrs.CompressionDefault)
s.SetRecordFormat(govrs.RecordTypeConfiguration, 1,
    govrs.Field{Name: "sample_rate_hz", Type: govrs.FieldDouble})
s.SetRecordFormat(govrs.RecordTypeData, 1,
    govrs.Field{Name: "counter", Type: govrs.FieldInt64},
    govrs.Field{Name: "gyro", Type: govrs.FieldDoubleArray})

s.CreateRecord(govrs.RecordTypeConfiguration, 0.0, map[string]any{"sample_rate_hz": 200.0})
s.CreateRecord(govrs.RecordTypeData, 0.005, map[string]any{
    "counter": int64(0),
    "gyro":    []float64{0.1, 0.2, 0.3},
})

if err := w.WriteToFile("out.vrs"); err != nil {
    log.Fatal(err)
}
```

Records across all streams are written sorted by timestamp. For an image stream,
declare the data record with `SetImageRecordFormat`, set the conventional
`image_width` / `image_height` / `image_pixel_format` `uint32` fields in the
configuration record, and pass raw pixel bytes to `CreateImageRecord`.

## Examples

```bash
make examples
./bin/create out.vrs   # write a 100-record sensor file
./bin/dump out.vrs     # print an overview (a tiny `vrs` CLI analogue)
```

## License

VRS is Apache-2.0. This binding follows the same license.
