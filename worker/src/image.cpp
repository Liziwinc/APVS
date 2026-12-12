#pragma GCC diagnostic push
#pragma GCC diagnostic ignored "-Wmissing-field-initializers"
#pragma GCC diagnostic ignored "-Wunused-but-set-variable"

#define STB_IMAGE_IMPLEMENTATION
#define STBI_FAILURE_USERMSG
#include "stb_image.h"

#define STB_IMAGE_WRITE_IMPLEMENTATION
#include "stb_image_write.h"

#pragma GCC diagnostic pop

#include "image.h"

#include <atomic>
#include <cerrno>
#include <cstdio>
#include <cstring>
#include <filesystem>
#include <string>
#include <sys/stat.h>
#include <unistd.h>

namespace apvs {
namespace {

// The API already rejects images above 50 MP; this is a second, independent
// guard against a rogue producer on the task queue.
constexpr std::size_t kMaxPixels = 100'000'000;

std::string make_temp_path(const std::string& path) {
  static std::atomic<unsigned long> counter{0};
  const auto pid = static_cast<unsigned long>(::getpid());
  const auto sequence = counter.fetch_add(1, std::memory_order_relaxed);
  return path + ".tmp." + std::to_string(pid) + "." +
         std::to_string(sequence);
}

}  // namespace

bool load_image(const std::string& path, Image& out, std::string& error) {
  int width = 0;
  int height = 0;
  int channels = 0;
  unsigned char* data = stbi_load(path.c_str(), &width, &height, &channels, 3);
  if (data == nullptr) {
    const char* reason = stbi_failure_reason();
    error = reason != nullptr ? reason : "unknown decode error";
    return false;
  }

  if (width <= 0 || height <= 0) {
    stbi_image_free(data);
    error = "decoded image has invalid dimensions";
    return false;
  }

  const std::size_t pixels = static_cast<std::size_t>(width) *
                             static_cast<std::size_t>(height);
  if (pixels > kMaxPixels) {
    stbi_image_free(data);
    error = "decoded image is too large";
    return false;
  }

  out.width = width;
  out.height = height;
  out.rgb.assign(data, data + pixels * 3);
  stbi_image_free(data);
  return true;
}

bool write_jpeg_atomic(const std::string& path, const Image& image,
                       int quality, std::string& error) {
  if (image.width <= 0 || image.height <= 0) {
    error = "image has invalid dimensions";
    return false;
  }
  const std::size_t expected = static_cast<std::size_t>(image.width) *
                               static_cast<std::size_t>(image.height) * 3;
  if (image.rgb.size() != expected) {
    error = "image buffer size does not match its dimensions";
    return false;
  }

  const std::filesystem::path target(path);
  std::error_code ec;
  if (target.has_parent_path()) {
    std::filesystem::create_directories(target.parent_path(), ec);
    if (ec) {
      error = "create output directory: " + ec.message();
      return false;
    }
  }

  const std::string temp_path = make_temp_path(path);
  const int written = stbi_write_jpg(temp_path.c_str(), image.width,
                                     image.height, 3, image.rgb.data(),
                                     quality);
  if (written == 0) {
    std::remove(temp_path.c_str());
    error = "JPEG encoder failed";
    return false;
  }

  if (::chmod(temp_path.c_str(), 0644) != 0) {
    error = "set output permissions: " + std::string(std::strerror(errno));
    std::remove(temp_path.c_str());
    return false;
  }

  std::filesystem::rename(temp_path, target, ec);
  if (ec) {
    error = "publish output file: " + ec.message();
    std::remove(temp_path.c_str());
    return false;
  }
  return true;
}

}  // namespace apvs
