#include <cstdint>
#include <filesystem>
#include <iostream>
#include <string>
#include <vector>

#include <nlohmann/json.hpp>

#include "filters.h"
#include "message.h"

namespace {

int failures = 0;

void check(bool condition, const std::string& message) {
  if (!condition) {
    std::cerr << "FAIL: " << message << '\n';
    ++failures;
  }
}

void test_filters() {
  const std::uint8_t red[3] = {255, 0, 0};
  std::uint8_t gray[3] = {0, 0, 0};
  apvs::apply_filter(apvs::Filter::Grayscale, red, gray, 1, 1);
  check(gray[0] == 76 && gray[1] == 76 && gray[2] == 76,
        "grayscale of red is 76");

  const std::uint8_t color[3] = {0, 128, 255};
  std::uint8_t inverted[3] = {0, 0, 0};
  apvs::apply_filter(apvs::Filter::Invert, color, inverted, 1, 1);
  check(inverted[0] == 255 && inverted[1] == 127 && inverted[2] == 0,
        "invert subtracts each channel from 255");

  constexpr int width = 5;
  constexpr int height = 5;
  std::vector<std::uint8_t> constant(width * height * 3);
  for (std::size_t i = 0; i < constant.size(); i += 3) {
    constant[i] = 10;
    constant[i + 1] = 20;
    constant[i + 2] = 30;
  }
  std::vector<std::uint8_t> blurred(constant.size());
  apvs::apply_filter(apvs::Filter::Blur, constant.data(), blurred.data(), width,
                     height);
  check(blurred == constant, "5x5 box blur keeps a constant image unchanged");

  const std::uint8_t single[3] = {1, 2, 3};
  std::uint8_t single_blurred[3] = {0, 0, 0};
  apvs::apply_filter(apvs::Filter::Blur, single, single_blurred, 1, 1);
  check(single_blurred[0] == 1 && single_blurred[1] == 2 &&
            single_blurred[2] == 3,
        "box blur clamps at the image border");

  check(!apvs::parse_filter("sepia").has_value(), "unknown filter is rejected");
  check(apvs::parse_filter(" Grayscale ").has_value(),
        "filter parsing trims and ignores case");
}

void test_message_validation() {
  const std::filesystem::path input_root = "/data/input";
  const std::filesystem::path output_root = "/data/output";
  std::string error;

  const std::string valid =
      R"({"task_id":"a1b2c3d4","filter":"grayscale","input_path":"/data/input/a1b2c3d4.jpg","output_path":"/data/output/a1b2c3d4.jpg"})";
  const auto parsed =
      apvs::parse_task_message(valid, input_root, output_root, error);
  check(parsed.has_value(), "valid task message parses: " + error);
  if (parsed.has_value()) {
    check(parsed->task_id == "a1b2c3d4", "task_id is preserved");
    check(parsed->filter == "grayscale", "filter is preserved");
  }

  const std::string unknown_filter =
      R"({"task_id":"a1b2c3d4","filter":"sepia","input_path":"/data/input/a1b2c3d4.jpg","output_path":"/data/output/a1b2c3d4.jpg"})";
  check(!apvs::parse_task_message(unknown_filter, input_root, output_root, error)
             .has_value(),
        "unsupported filter is rejected");
  check(apvs::extract_task_id(unknown_filter) == "a1b2c3d4",
        "task_id is still recoverable for a failed result");

  const std::string traversal =
      R"({"task_id":"a1b2c3d4","filter":"grayscale","input_path":"/data/input/../output/a1b2c3d4.jpg","output_path":"/data/output/a1b2c3d4.jpg"})";
  check(!apvs::parse_task_message(traversal, input_root, output_root, error)
             .has_value(),
        "path traversal is rejected");

  const std::string wrong_output =
      R"({"task_id":"a1b2c3d4","filter":"grayscale","input_path":"/data/input/a1b2c3d4.png","output_path":"/data/output/a1b2c3d4.png"})";
  check(!apvs::parse_task_message(wrong_output, input_root, output_root, error)
             .has_value(),
        "non-JPEG output path is rejected");

  check(!apvs::parse_task_message("not-json", input_root, output_root, error)
             .has_value(),
        "broken JSON is rejected");
  check(!apvs::extract_task_id("{\"task_id\":123}").has_value(),
        "non-string task_id is rejected");
}

void test_result_serialization() {
  apvs::TaskResult done;
  done.task_id = "a1b2c3d4";
  done.ok = true;
  done.duration_ms = 38;

  const auto done_json =
      nlohmann::json::parse(apvs::serialize_result(done, "cpp-worker-1"));
  check(done_json["task_id"] == "a1b2c3d4", "result task_id");
  check(done_json["status"] == "done", "done result status");
  check(done_json["worker_id"] == "cpp-worker-1", "result worker_id");
  check(done_json["duration_ms"] == 38, "result duration_ms");
  check(done_json["error"].is_null(), "done result has null error");

  apvs::TaskResult failed;
  failed.task_id = "a1b2c3d4";
  failed.ok = false;
  failed.error = "boom";
  const auto failed_json =
      nlohmann::json::parse(apvs::serialize_result(failed, "cpp-worker-1"));
  check(failed_json["status"] == "failed", "failed result status");
  check(failed_json["error"] == "boom", "failed result error text");

  apvs::TaskResult empty_failure;
  empty_failure.task_id = "a1b2c3d4";
  const auto empty_json =
      nlohmann::json::parse(apvs::serialize_result(empty_failure, "worker"));
  check(!empty_json["error"].get<std::string>().empty(),
        "failed result always has a non-empty error");

  const std::string utf8 = u8"абв";
  check(apvs::truncate_utf8(utf8, 2) == u8"аб",
        "UTF-8 truncation keeps whole code points");
  check(apvs::truncate_utf8(utf8, 10) == utf8,
        "UTF-8 truncation keeps short strings");
}

}  // namespace

int main() {
  test_filters();
  test_message_validation();
  test_result_serialization();

  if (failures != 0) {
    std::cerr << failures << " test(s) failed\n";
    return 1;
  }
  std::cout << "worker tests passed\n";
  return 0;
}
