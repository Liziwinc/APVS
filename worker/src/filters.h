#pragma once

#include <cstdint>
#include <optional>
#include <string>

namespace apvs {

enum class Filter { Grayscale, Invert, Blur };

std::optional<Filter> parse_filter(const std::string& raw);

const char* filter_name(Filter filter);

// Applies filter to RGB8 pixels. src and dst must each hold width*height*3
// bytes. dst may not alias src.
void apply_filter(Filter filter, const std::uint8_t* src, std::uint8_t* dst,
                  int width, int height);

}  // namespace apvs
