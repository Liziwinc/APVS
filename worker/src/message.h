#pragma once

#include <cstddef>
#include <filesystem>
#include <optional>
#include <string>

namespace apvs {

struct TaskMessage {
  std::string task_id;
  std::string filter;
  std::string input_path;
  std::string output_path;
};

struct TaskResult {
  std::string task_id;
  bool ok = false;
  long long duration_ms = 0;
  std::optional<std::string> error;
};

// Parses and validates one image_tasks message. Paths must stay inside the
// configured input/output roots; this rejects a rogue producer even though the
// API already builds the paths itself.
std::optional<TaskMessage> parse_task_message(
    const std::string& body, const std::filesystem::path& input_root,
    const std::filesystem::path& output_root, std::string& error);

// Extracts a syntactically valid task_id from an otherwise invalid message so
// the worker can still report a failed result instead of leaving the task
// pending forever.
std::optional<std::string> extract_task_id(const std::string& body);

std::string serialize_result(const TaskResult& result,
                             const std::string& worker_id);

std::string truncate_utf8(const std::string& text, std::size_t max_code_points);

}  // namespace apvs
