#include <algorithm>
#include <chrono>
#include <csignal>
#include <cstdint>
#include <cstdlib>
#include <filesystem>
#include <stdexcept>
#include <string>
#include <thread>
#include <vector>

#include "amqp_client.h"
#include "config.h"
#include "filters.h"
#include "image.h"
#include "log.h"
#include "message.h"

namespace {

volatile std::sig_atomic_t g_stop = 0;

void handle_signal(int) { g_stop = 1; }

bool sleep_interruptible(std::chrono::milliseconds duration) {
  const auto deadline = std::chrono::steady_clock::now() + duration;
  while (g_stop == 0 && std::chrono::steady_clock::now() < deadline) {
    const auto remaining = std::chrono::duration_cast<std::chrono::milliseconds>(
        deadline - std::chrono::steady_clock::now());
    const auto slice =
        std::min(remaining, std::chrono::milliseconds(200));
    if (slice.count() <= 0) break;
    std::this_thread::sleep_for(slice);
  }
  return g_stop == 0;
}

struct ProcessedImage {
  bool ok = false;
  long long duration_ms = 0;
  std::string error;
};

ProcessedImage process_image(const apvs::TaskMessage& task,
                             const apvs::Config& config) {
  ProcessedImage result;

  const auto filter = apvs::parse_filter(task.filter);
  if (!filter.has_value()) {
    result.error = "unsupported filter: " + task.filter;
    return result;
  }

  apvs::Image input;
  std::string error;
  if (!apvs::load_image(task.input_path, input, error)) {
    result.error = "load input image: " + error;
    return result;
  }

  std::vector<std::uint8_t> filtered(input.rgb.size());
  try {
    const auto start = std::chrono::steady_clock::now();
    apvs::apply_filter(*filter, input.rgb.data(), filtered.data(), input.width,
                       input.height);
    const auto finish = std::chrono::steady_clock::now();
    result.duration_ms = std::chrono::duration_cast<std::chrono::milliseconds>(
                             finish - start)
                             .count();
  } catch (const std::exception& exception) {
    result.error = "apply filter: " + std::string(exception.what());
    return result;
  }

  apvs::Image output;
  output.width = input.width;
  output.height = input.height;
  output.rgb = std::move(filtered);

  if (!apvs::write_jpeg_atomic(task.output_path, output, config.jpeg_quality,
                               error)) {
    result.error = "write output image: " + error;
    return result;
  }

  result.ok = true;
  return result;
}

void publish_result_and_ack(apvs::AmqpClient& client,
                            const apvs::Config& config,
                            const apvs::TaskResult& result,
                            std::uint64_t delivery_tag) {
  const std::string payload =
      apvs::serialize_result(result, config.worker_id);

  if (!client.publish_confirmed(config.results_queue, payload, result.task_id,
                                config.confirm_timeout_ms)) {
    apvs::logx::error("result confirmation timed out, requeueing task " +
                      result.task_id);
    client.nack(delivery_tag, true);
    throw std::runtime_error("result was not confirmed by the broker");
  }

  // The result is durable on the broker; only now is it safe to drop the task.
  client.ack(delivery_tag);
}

void handle_envelope(apvs::AmqpClient& client, const apvs::Config& config,
                     const amqp_envelope_t& envelope) {
  const auto delivery_tag = envelope.delivery_tag;
  const std::string body =
      envelope.message.body.bytes != nullptr
          ? std::string(
                reinterpret_cast<const char*>(envelope.message.body.bytes),
                envelope.message.body.len)
          : std::string();

  const std::filesystem::path input_root =
      std::filesystem::path(config.data_dir) / "input";
  const std::filesystem::path output_root =
      std::filesystem::path(config.data_dir) / "output";

  std::string error;
  const auto task =
      apvs::parse_task_message(body, input_root, output_root, error);
  if (!task.has_value()) {
    apvs::logx::warn("invalid task message: " + error);
    const auto task_id = apvs::extract_task_id(body);
    if (!task_id.has_value()) {
      apvs::logx::warn("dropping task message without a usable task_id");
      client.nack(delivery_tag, false);
      return;
    }

    apvs::TaskResult failure;
    failure.task_id = *task_id;
    failure.ok = false;
    failure.duration_ms = 0;
    failure.error = "invalid task message: " + error;
    publish_result_and_ack(client, config, failure, delivery_tag);
    return;
  }

  apvs::logx::info("task received task_id=" + task->task_id +
                   " filter=" + task->filter);

  const ProcessedImage processed = process_image(*task, config);

  apvs::TaskResult result;
  result.task_id = task->task_id;
  result.ok = processed.ok;
  result.duration_ms = processed.duration_ms;
  if (!processed.ok) {
    result.error = processed.error;
    apvs::logx::warn("task failed task_id=" + task->task_id +
                     " error=" + processed.error);
  } else {
    apvs::logx::info("task processed task_id=" + task->task_id +
                     " duration_ms=" + std::to_string(processed.duration_ms));
  }

  publish_result_and_ack(client, config, result, delivery_tag);
}

}  // namespace

int main() {
  apvs::logx::set_level_from_env();
  std::signal(SIGINT, handle_signal);
  std::signal(SIGTERM, handle_signal);

  apvs::Config config;
  try {
    config = apvs::load_config();
  } catch (const std::exception& exception) {
    apvs::logx::error("invalid configuration: " +
                      std::string(exception.what()));
    return 2;
  }

  apvs::logx::info("worker starting worker_id=" + config.worker_id +
                   " data_dir=" + config.data_dir + " rabbitmq=" +
                   config.amqp.host + ":" + std::to_string(config.amqp.port) +
                   " vhost=" + config.amqp.vhost);

  std::chrono::milliseconds backoff(1000);

  while (g_stop == 0) {
    try {
      apvs::AmqpClient client(config);
      client.connect();
      client.declare_durable_queue(config.tasks_queue);
      client.declare_durable_queue(config.results_queue);
      client.set_prefetch(1);
      client.enable_confirms();
      client.start_consumer(config.tasks_queue);

      apvs::logx::info("worker ready queue=" + config.tasks_queue);
      backoff = std::chrono::milliseconds(1000);

      while (g_stop == 0) {
        amqp_envelope_t envelope{};
        const auto outcome = client.consume(envelope, config.consume_timeout_ms);
        if (outcome == apvs::ConsumeOutcome::Timeout) continue;

        struct EnvelopeGuard {
          amqp_envelope_t* value;
          ~EnvelopeGuard() { amqp_destroy_envelope(value); }
        } guard{&envelope};

        handle_envelope(client, config, envelope);
      }
    } catch (const std::exception& exception) {
      if (g_stop != 0) break;
      apvs::logx::error("worker disconnected: " +
                        std::string(exception.what()));
      apvs::logx::info("reconnecting in " +
                       std::to_string(backoff.count()) + " ms");
      if (!sleep_interruptible(backoff)) break;
      backoff = std::min(backoff * 2, std::chrono::milliseconds(30000));
    }
  }

  apvs::logx::info("worker stopped worker_id=" + config.worker_id);
  return 0;
}
