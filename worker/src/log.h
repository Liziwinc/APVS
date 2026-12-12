#pragma once

#include <chrono>
#include <cstdio>
#include <cstdlib>
#include <ctime>
#include <iostream>
#include <string>

namespace apvs::logx {

enum class Level { Debug = 0, Info = 1, Warn = 2, Error = 3 };

inline Level threshold = Level::Info;

inline Level parse_level(const std::string& raw) {
  std::string value;
  value.reserve(raw.size());
  for (char c : raw) {
    if (c >= 'A' && c <= 'Z') {
      value.push_back(static_cast<char>(c - 'A' + 'a'));
    } else {
      value.push_back(c);
    }
  }
  if (value == "debug") return Level::Debug;
  if (value == "warn" || value == "warning") return Level::Warn;
  if (value == "error") return Level::Error;
  return Level::Info;
}

inline void set_level_from_env() {
  const char* raw = std::getenv("LOG_LEVEL");
  threshold = parse_level(raw != nullptr ? raw : "info");
}

inline const char* level_name(Level level) {
  switch (level) {
    case Level::Debug:
      return "DEBUG";
    case Level::Info:
      return "INFO";
    case Level::Warn:
      return "WARN";
    case Level::Error:
      return "ERROR";
  }
  return "INFO";
}

inline std::string timestamp_utc() {
  using namespace std::chrono;
  const auto now = system_clock::now();
  const std::time_t seconds = system_clock::to_time_t(now);
  const auto millis = duration_cast<milliseconds>(now.time_since_epoch()) % 1000;
  std::tm tm{};
  gmtime_r(&seconds, &tm);
  char buffer[64];
  std::snprintf(buffer, sizeof(buffer), "%04d-%02d-%02dT%02d:%02d:%02d.%03dZ",
                tm.tm_year + 1900, tm.tm_mon + 1, tm.tm_mday, tm.tm_hour,
                tm.tm_min, tm.tm_sec, static_cast<int>(millis.count()));
  return std::string(buffer);
}

inline void write(Level level, const std::string& message) {
  if (static_cast<int>(level) < static_cast<int>(threshold)) return;
  std::cerr << timestamp_utc() << ' ' << level_name(level) << ' ' << message
            << std::endl;
}

inline void debug(const std::string& message) { write(Level::Debug, message); }
inline void info(const std::string& message) { write(Level::Info, message); }
inline void warn(const std::string& message) { write(Level::Warn, message); }
inline void error(const std::string& message) { write(Level::Error, message); }

}  // namespace apvs::logx
