/*
 * Shared helpers for the govrs bridge implementation (C++ only, not part of the
 * public C ABI).
 */
#ifndef GOVRS_BRIDGE_UTIL_H
#define GOVRS_BRIDGE_UTIL_H

#include <cstdlib>
#include <cstring>
#include <string>

#include <vrs/Record.h>

namespace govrs_bridge {

// Duplicate a std::string into a malloc'd C string owned by the caller (freed
// via govrs_free_string).
inline char* dupString(const std::string& s) {
  char* out = static_cast<char*>(malloc(s.size() + 1));
  if (out != nullptr) {
    memcpy(out, s.c_str(), s.size() + 1);
  }
  return out;
}

// Append a JSON-escaped string (without surrounding quotes) to out.
inline void appendJsonEscaped(std::string& out, const std::string& s) {
  for (char c : s) {
    switch (c) {
      case '"':
        out += "\\\"";
        break;
      case '\\':
        out += "\\\\";
        break;
      case '\n':
        out += "\\n";
        break;
      case '\r':
        out += "\\r";
        break;
      case '\t':
        out += "\\t";
        break;
      default:
        if (static_cast<unsigned char>(c) < 0x20) {
          char buf[8];
          snprintf(buf, sizeof(buf), "\\u%04x", c);
          out += buf;
        } else {
          out += c;
        }
    }
  }
}

// Append a quoted, escaped JSON string.
inline void appendJsonString(std::string& out, const std::string& s) {
  out += '"';
  appendJsonEscaped(out, s);
  out += '"';
}

// Map a GOVRS_RECORD_* code to a vrs::Record::Type.
inline vrs::Record::Type recordTypeFromCode(int code) {
  switch (code) {
    case 1:
      return vrs::Record::Type::STATE;
    case 2:
      return vrs::Record::Type::CONFIGURATION;
    case 3:
      return vrs::Record::Type::DATA;
    default:
      return vrs::Record::Type::UNDEFINED;
  }
}

// Lowercase record-type name matching pyvrs conventions.
inline const char* recordTypeName(vrs::Record::Type type) {
  switch (type) {
    case vrs::Record::Type::STATE:
      return "state";
    case vrs::Record::Type::CONFIGURATION:
      return "configuration";
    case vrs::Record::Type::DATA:
      return "data";
    case vrs::Record::Type::TAGS:
      return "tags";
    default:
      return "undefined";
  }
}

} // namespace govrs_bridge

#endif // GOVRS_BRIDGE_UTIL_H
