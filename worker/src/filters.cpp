#include "filters.h"

#include <algorithm>
#include <cctype>
#include <cmath>
#include <cstddef>
#include <stdexcept>

namespace apvs {
namespace {

std::uint8_t round_to_byte(double value) {
  if (value <= 0.0) return 0;
  if (value >= 255.0) return 255;
  return static_cast<std::uint8_t>(std::lround(value));
}

}  // namespace

std::optional<Filter> parse_filter(const std::string& raw) {
  const auto begin = raw.find_first_not_of(" \t\r\n");
  if (begin == std::string::npos) return std::nullopt;
  const auto end = raw.find_last_not_of(" \t\r\n");
  std::string value;
  value.reserve(end - begin + 1);
  for (std::size_t i = begin; i <= end; ++i) {
    const unsigned char c = static_cast<unsigned char>(raw[i]);
    value.push_back(static_cast<char>(std::tolower(c)));
  }

  if (value == "grayscale") return Filter::Grayscale;
  if (value == "invert") return Filter::Invert;
  if (value == "blur") return Filter::Blur;
  return std::nullopt;
}

const char* filter_name(Filter filter) {
  switch (filter) {
    case Filter::Grayscale:
      return "grayscale";
    case Filter::Invert:
      return "invert";
    case Filter::Blur:
      return "blur";
  }
  return "unknown";
}

void apply_filter(Filter filter, const std::uint8_t* src, std::uint8_t* dst,
                  int width, int height) {
  if (width <= 0 || height <= 0) {
    throw std::invalid_argument("image dimensions must be positive");
  }
  if (src == nullptr || dst == nullptr) {
    throw std::invalid_argument("image buffers must not be null");
  }

  switch (filter) {
    case Filter::Grayscale:
#pragma omp parallel for schedule(static)
      for (int y = 0; y < height; ++y) {
        const std::size_t row =
            static_cast<std::size_t>(y) * static_cast<std::size_t>(width) * 3;
        for (int x = 0; x < width; ++x) {
          const std::size_t index =
              row + static_cast<std::size_t>(x) * 3;
          const double value = 0.299 * src[index] + 0.587 * src[index + 1] +
                               0.114 * src[index + 2];
          const std::uint8_t gray = round_to_byte(value);
          dst[index] = gray;
          dst[index + 1] = gray;
          dst[index + 2] = gray;
        }
      }
      break;

    case Filter::Invert:
#pragma omp parallel for schedule(static)
      for (int y = 0; y < height; ++y) {
        const std::size_t row =
            static_cast<std::size_t>(y) * static_cast<std::size_t>(width) * 3;
        for (int x = 0; x < width; ++x) {
          const std::size_t index =
              row + static_cast<std::size_t>(x) * 3;
          dst[index] = static_cast<std::uint8_t>(255 - src[index]);
          dst[index + 1] = static_cast<std::uint8_t>(255 - src[index + 1]);
          dst[index + 2] = static_cast<std::uint8_t>(255 - src[index + 2]);
        }
      }
      break;

    case Filter::Blur: {
      constexpr int radius = 2;
      constexpr int kernel = 5;
      constexpr int area = kernel * kernel;
#pragma omp parallel for schedule(static)
      for (int y = 0; y < height; ++y) {
        for (int x = 0; x < width; ++x) {
          int sum_r = 0;
          int sum_g = 0;
          int sum_b = 0;
          for (int dy = -radius; dy <= radius; ++dy) {
            int sample_y = y + dy;
            if (sample_y < 0) sample_y = 0;
            if (sample_y >= height) sample_y = height - 1;
            const std::size_t row =
                static_cast<std::size_t>(sample_y) *
                static_cast<std::size_t>(width) * 3;
            for (int dx = -radius; dx <= radius; ++dx) {
              int sample_x = x + dx;
              if (sample_x < 0) sample_x = 0;
              if (sample_x >= width) sample_x = width - 1;
              const std::size_t index =
                  row + static_cast<std::size_t>(sample_x) * 3;
              sum_r += src[index];
              sum_g += src[index + 1];
              sum_b += src[index + 2];
            }
          }
          const std::size_t index =
              (static_cast<std::size_t>(y) * static_cast<std::size_t>(width) +
               static_cast<std::size_t>(x)) *
              3;
          dst[index] = static_cast<std::uint8_t>((sum_r + area / 2) / area);
          dst[index + 1] =
              static_cast<std::uint8_t>((sum_g + area / 2) / area);
          dst[index + 2] =
              static_cast<std::uint8_t>((sum_b + area / 2) / area);
        }
      }
      break;
    }
  }
}

}  // namespace apvs
