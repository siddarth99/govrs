# Builds libgovrs_bridge, a single shared library that statically links the VRS
# C++ archives and exposes the pure-C ABI declared in bridge.h. cgo links only
# this one shared library.
#
# We deliberately link the installed .a archives directly rather than using
# find_package(vrslib): the installed vrslib CMake config re-runs VRS's
# LibrariesSetup.cmake, which unconditionally re-fetches and rebuilds Ocean at
# configure time. Linking the archives directly is faster and self-contained.

cmake_minimum_required(VERSION 3.16)
project(govrs_bridge LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_POSITION_INDEPENDENT_CODE ON)

if(NOT VRS_INSTALL_DIR)
  message(FATAL_ERROR "VRS_INSTALL_DIR must be set to the vrs install prefix")
endif()
if(NOT HOMEBREW_PREFIX)
  set(HOMEBREW_PREFIX "/opt/homebrew")
endif()

file(GLOB VRS_ARCHIVES "${VRS_INSTALL_DIR}/lib/*.a")
if(NOT VRS_ARCHIVES)
  message(FATAL_ERROR "No .a archives found in ${VRS_INSTALL_DIR}/lib — run `make libvrs` first")
endif()

add_library(govrs_bridge SHARED
  bridge_reader.cpp
  bridge_writer.cpp
)

target_include_directories(govrs_bridge PRIVATE
  "${CMAKE_CURRENT_SOURCE_DIR}"
  "${VRS_INSTALL_DIR}/include"
  "${HOMEBREW_PREFIX}/include"
)

# External (Homebrew) dependencies pulled in by the VRS archives.
find_library(LZ4_LIB       lz4       HINTS "${HOMEBREW_PREFIX}/lib")
find_library(ZSTD_LIB      zstd      HINTS "${HOMEBREW_PREFIX}/lib")
find_library(XXHASH_LIB    xxhash    HINTS "${HOMEBREW_PREFIX}/lib")
find_library(FMT_LIB       fmt       HINTS "${HOMEBREW_PREFIX}/lib")
find_library(PNG_LIB       png       HINTS "${HOMEBREW_PREFIX}/lib")
find_library(JPEG_LIB      jpeg      HINTS "${HOMEBREW_PREFIX}/lib")
find_library(TURBOJPEG_LIB turbojpeg HINTS "${HOMEBREW_PREFIX}/lib")
find_library(Z_LIB         z)

set(EXTERNAL_LIBS
  ${LZ4_LIB} ${ZSTD_LIB} ${XXHASH_LIB} ${FMT_LIB}
  ${PNG_LIB} ${JPEG_LIB} ${TURBOJPEG_LIB} ${Z_LIB})

if(APPLE)
  # ld64 resolves inter-archive symbols globally; no grouping needed.
  target_link_libraries(govrs_bridge PRIVATE ${VRS_ARCHIVES} ${EXTERNAL_LIBS})
else()
  target_link_libraries(govrs_bridge PRIVATE
    -Wl,--start-group ${VRS_ARCHIVES} -Wl,--end-group ${EXTERNAL_LIBS})
endif()
