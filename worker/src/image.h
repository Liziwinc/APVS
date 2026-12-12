#pragma once

#include <cstdint>
#include <string>
#include <vector>

namespace apvs {

struct Image {
  int width = 0;
  int height = 0;
  // Interleaved RGB8, width * height * 3 bytes.
  std::vector<std::uint8_t> rgb;
};

bool load_image(const std::string& path, Image& out, std::string& error);

// Writes a JPEG through a temporary file in the destination directory and
// atomically renames it into place. This keeps the API from serving a partially
// written output file.
bool write_jpeg_atomic(const std::string& path, const Image& image,
                       int quality, std::string& error);

}  // namespace apvs
