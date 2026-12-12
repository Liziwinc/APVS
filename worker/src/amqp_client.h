#pragma once

#include <cstdint>
#include <string>

#include <amqp.h>

#include "config.h"

namespace apvs {

enum class ConsumeOutcome { Message, Timeout };

// Thin RAII wrapper around rabbitmq-c. A single connection and channel are used
// for both consuming tasks and publishing results; prefetch is 1, so a confirm
// wait never competes with a delivery for the same channel.
class AmqpClient {
 public:
  explicit AmqpClient(const Config& config);
  ~AmqpClient();

  AmqpClient(const AmqpClient&) = delete;
  AmqpClient& operator=(const AmqpClient&) = delete;

  void connect();
  void disconnect() noexcept;
  bool connected() const noexcept { return connection_ != nullptr; }

  void declare_durable_queue(const std::string& queue);
  void set_prefetch(std::uint16_t count);
  void enable_confirms();
  void start_consumer(const std::string& queue);

  ConsumeOutcome consume(amqp_envelope_t& envelope, int timeout_ms);
  void ack(std::uint64_t delivery_tag);
  void nack(std::uint64_t delivery_tag, bool requeue);

  bool publish_confirmed(const std::string& queue, const std::string& body,
                         const std::string& message_id, int timeout_ms);

 private:
  void ensure_connected() const;
  bool wait_for_confirm(std::uint64_t sequence, int timeout_ms);

  [[noreturn]] static void throw_rpc(const amqp_rpc_reply_t& reply,
                                     const char* context);
  static void check_rpc(const amqp_rpc_reply_t& reply, const char* context);

  Config config_;
  amqp_connection_state_t connection_ = nullptr;
  amqp_channel_t channel_ = 1;
  std::uint64_t publish_sequence_ = 0;
  bool consumer_started_ = false;
};

}  // namespace apvs
