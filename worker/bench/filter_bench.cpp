#include <chrono>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <vector>

#include "filters.h"

// Standalone OpenMP scaling check for the grayscale filter. It deliberately
// runs outside RabbitMQ and file I/O so the effect of OMP_NUM_THREADS is not
// hidden by the API result consumer or the upload phase.
int main() {
  constexpr int width = 1920;
  constexpr int height = 1080;
  constexpr int iterations = 50;

  std::vector<std::uint8_t> src(static_cast<std::size_t>(width) * height * 3);
  std::vector<std::uint8_t> dst(src.size());
  for (std::size_t i = 0; i < src.size(); ++i) {
    src[i] = static_cast<std::uint8_t>(i * 31 + 7);
  }

  const auto start = std::chrono::steady_clock::now();
  for (int i = 0; i < iterations; ++i) {
    apvs::apply_filter(apvs::Filter::Grayscale, src.data(), dst.data(), width,
                       height);
  }
  const auto finish = std::chrono::steady_clock::now();
  const double ms =
      std::chrono::duration<double, std::milli>(finish - start).count() /
      iterations;

  const char* threads = std::getenv("OMP_NUM_THREADS");
  std::printf("OMP_NUM_THREADS=%s  %.3f ms/frame  checksum=%u\n",
              threads != nullptr ? threads : "?", ms, dst[12345]);
  return 0;
}
