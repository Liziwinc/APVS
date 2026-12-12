#include "message.h"

#include <algorithm>
#include <cctype>
#include <string>

#include <nlohmann/json.hpp>

#include "filters.h"

namespace apvs {
namespace {

bool has_control_chars(const std::string& value) {
  for (unsigned char c : value) {
    if (c < 0x20 || c == 0x7f) return true;
  }
  return false;
}

bool is_valid_task_id(const std::string& value) {
  return !value.empty() && value.size() <= 256 && !has_control_chars(value);
}

bool is_within(const std::filesystem::path& path,
               const std::filesystem::path& root) {
  const auto normalized_path = path.lexically_normal();
  const auto normalized_root = root.lexically_normal();
  if (normalized_path == normalized_root) return false;
  auto path_it = normalized_path.begin();
  for (auto root_it = normalized_root.begin(); root_it != normalized_root.end();
       ++root_it, ++path_it) {
    if (path_it == normalized_path.end() || *path_it != *root_it) {
      return false;
    }
  }
  return true;
}

std::string lowercase_extension(const std::filesystem::path& path) {
  std::string extension = path.extension().string();
  std::transform(extension.begin(), extension.end(), extension.begin(),
                 [](unsigned char c) {
                   return static_cast<char>(std::tolower(c));
                 });
  return extension;
}

bool has_input_extension(const std::filesystem::path& path) {
  const std::string extension = lowercase_extension(path);
  return extension == ".jpg" || extension == ".jpeg" || extension == ".png";
}

bool has_output_extension(const std::filesystem::path& path) {
  const std::string extension = lowercase_extension(path);
  return extension == ".jpg" || extension == ".jpeg";
}

bool read_string(const nlohmann::json& object, const char* key,
                 std::string& out) {
  const auto it = object.find(key);
  if (it == object.end() || !it->is_string()) return false;
  out = it->get<std::string>();
  return true;
}

}  // namespace

std::optional<TaskMessage> parse_task_message(
    const std::string& body, const std::filesystem::path& input_root,
    const std::filesystem::path& output_root, std::string& error) {
  nlohmann::json object = nlohmann::json::parse(body, nullptr, false);
  if (object.is_discarded()) {
    error = "body is not valid JSON";
    return std::nullopt;
  }
  if (!object.is_object()) {
    error = "body must be a JSON object";
    return std::nullopt;
  }

  TaskMessage message;
  if (!read_string(object, "task_id", message.task_id)) {
    error = "field task_id must be a string";
    return std::nullopt;
  }
  if (!read_string(object, "filter", message.filter)) {
    error = "field filter must be a string";
    return std::nullopt;
  }
  if (!read_string(object, "input_path", message.input_path)) {
    error = "field input_path must be a string";
    return std::nullopt;
  }
  if (!read_string(object, "output_path", message.output_path)) {
    error = "field output_path must be a string";
    return std::nullopt;
  }

  if (!is_valid_task_id(message.task_id)) {
    error = "field task_id is invalid";
    return std::nullopt;
  }
  if (has_control_chars(message.filter) || message.filter.empty()) {
    error = "field filter is invalid";
    return std::nullopt;
  }
  if (!parse_filter(message.filter).has_value()) {
    error = "field filter is not supported";
    return std::nullopt;
  }

  if (message.input_path.empty() || has_control_chars(message.input_path)) {
    error = "field input_path is invalid";
    return std::nullopt;
  }
  if (message.output_path.empty() || has_control_chars(message.output_path)) {
    error = "field output_path is invalid";
    return std::nullopt;
  }

  const std::filesystem::path input_path(message.input_path);
  const std::filesystem::path output_path(message.output_path);

  if (!input_path.is_absolute()) {
    error = "input_path must be absolute";
    return std::nullopt;
  }
  if (!output_path.is_absolute()) {
    error = "output_path must be absolute";
    return std::nullopt;
  }
  if (!is_within(input_path, input_root)) {
    error = "input_path escapes the data input directory";
    return std::nullopt;
  }
  if (!is_within(output_path, output_root)) {
    error = "output_path escapes the data output directory";
    return std::nullopt;
  }
  if (!has_input_extension(input_path)) {
    error = "input_path must point to a jpg, jpeg or png file";
    return std::nullopt;
  }
  if (!has_output_extension(output_path)) {
    error = "output_path must point to a jpg file";
    return std::nullopt;
  }

  return message;
}

std::optional<std::string> extract_task_id(const std::string& body) {
  nlohmann::json object = nlohmann::json::parse(body, nullptr, false);
  if (object.is_discarded() || !object.is_object()) return std::nullopt;
  const auto it = object.find("task_id");
  if (it == object.end() || !it->is_string()) return std::nullopt;
  const std::string task_id = it->get<std::string>();
  if (!is_valid_task_id(task_id)) return std::nullopt;
  return task_id;
}

std::string serialize_result(const TaskResult& result,
                             const std::string& worker_id) {
  nlohmann::json object;
  object["task_id"] = result.task_id;
  object["status"] = result.ok ? "done" : "failed";
  object["worker_id"] = worker_id;
  object["duration_ms"] = result.duration_ms < 0 ? 0 : result.duration_ms;
  if (result.ok) {
    object["error"] = nullptr;
  } else {
    std::string error = result.error.value_or("");
    if (error.empty()) error = "unknown worker error";
    object["error"] = truncate_utf8(error, 1024);
  }
  return object.dump();
}

std::string truncate_utf8(const std::string& text,
                          std::size_t max_code_points) {
  std::size_t code_points = 0;
  std::size_t index = 0;
  while (index < text.size() && code_points < max_code_points) {
    const unsigned char lead = static_cast<unsigned char>(text[index]);
    std::size_t length = 1;
    if ((lead & 0x80) == 0x00) {
      length = 1;
    } else if ((lead & 0xe0) == 0xc0) {
      length = 2;
    } else if ((lead & 0xf0) == 0xe0) {
      length = 3;
    } else if ((lead & 0xf8) == 0xf0) {
      length = 4;
    }
    if (index + length > text.size()) break;
    index += length;
    ++code_points;
  }
  return text.substr(0, index);
}

}  // namespace apvs
