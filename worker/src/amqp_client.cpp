#include "amqp_client.h"

#include <algorithm>
#include <chrono>
#include <cstdint>
#include <cstdio>
#include <ctime>
#include <stdexcept>
#include <string>

#include <amqp_tcp_socket.h>

namespace apvs {
namespace {

std::string amqp_status_message(int status) {
  const char* text = amqp_error_string2(status);
  return text != nullptr ? std::string(text) : std::string("unknown error");
}

}  // namespace

AmqpClient::AmqpClient(const Config& config) : config_(config) {}

AmqpClient::~AmqpClient() { disconnect(); }

void AmqpClient::connect() {
  disconnect();

  try {
    connection_ = amqp_new_connection();
    if (connection_ == nullptr) {
      throw std::runtime_error("amqp_new_connection failed");
    }

    amqp_socket_t* socket = amqp_tcp_socket_new(connection_);
    if (socket == nullptr) {
      throw std::runtime_error("amqp_tcp_socket_new failed");
    }

    const int open_status = amqp_socket_open(
        socket, config_.amqp.host.c_str(), config_.amqp.port);
    if (open_status != AMQP_STATUS_OK) {
      throw std::runtime_error("amqp_socket_open " + config_.amqp.host + ":" +
                               std::to_string(config_.amqp.port) + ": " +
                               amqp_status_message(open_status));
    }

    const amqp_rpc_reply_t login = amqp_login(
        connection_, config_.amqp.vhost.c_str(), 0, 131072, 10,
        AMQP_SASL_METHOD_PLAIN, config_.amqp.username.c_str(),
        config_.amqp.password.c_str());
    check_rpc(login, "amqp.login");

    amqp_channel_open(connection_, channel_);
    check_rpc(amqp_get_rpc_reply(connection_), "channel.open");

    publish_sequence_ = 0;
    consumer_started_ = false;
  } catch (...) {
    disconnect();
    throw;
  }
}

void AmqpClient::disconnect() noexcept {
  if (connection_ == nullptr) return;
  (void)amqp_channel_close(connection_, channel_, AMQP_REPLY_SUCCESS);
  (void)amqp_connection_close(connection_, AMQP_REPLY_SUCCESS);
  (void)amqp_destroy_connection(connection_);
  connection_ = nullptr;
  publish_sequence_ = 0;
  consumer_started_ = false;
}

void AmqpClient::ensure_connected() const {
  if (connection_ == nullptr) {
    throw std::runtime_error("AMQP connection is not open");
  }
}

void AmqpClient::declare_durable_queue(const std::string& queue) {
  ensure_connected();
  const std::string context = "queue.declare " + queue;
  amqp_queue_declare(connection_, channel_, amqp_cstring_bytes(queue.c_str()),
                     0, 1, 0, 0, amqp_empty_table);
  check_rpc(amqp_get_rpc_reply(connection_), context.c_str());
}

void AmqpClient::set_prefetch(std::uint16_t count) {
  ensure_connected();
  amqp_basic_qos(connection_, channel_, 0, count, 0);
  check_rpc(amqp_get_rpc_reply(connection_), "basic.qos");
}

void AmqpClient::enable_confirms() {
  ensure_connected();
  amqp_confirm_select(connection_, channel_);
  check_rpc(amqp_get_rpc_reply(connection_), "confirm.select");
}

void AmqpClient::start_consumer(const std::string& queue) {
  ensure_connected();
  const std::string context = "basic.consume " + queue;
  amqp_basic_consume(connection_, channel_, amqp_cstring_bytes(queue.c_str()),
                     amqp_empty_bytes, 0, 0, 0, amqp_empty_table);
  check_rpc(amqp_get_rpc_reply(connection_), context.c_str());
  consumer_started_ = true;
}

ConsumeOutcome AmqpClient::consume(amqp_envelope_t& envelope, int timeout_ms) {
  ensure_connected();
  if (!consumer_started_) {
    throw std::runtime_error("consumer is not started");
  }

  struct timeval timeout {};
  timeout.tv_sec = timeout_ms / 1000;
  timeout.tv_usec = (timeout_ms % 1000) * 1000;

  const amqp_rpc_reply_t reply =
      amqp_consume_message(connection_, &envelope, &timeout, 0);
  if (reply.reply_type == AMQP_RESPONSE_NORMAL) {
    return ConsumeOutcome::Message;
  }
  if (reply.reply_type == AMQP_RESPONSE_LIBRARY_EXCEPTION) {
    if (reply.library_error == AMQP_STATUS_TIMEOUT) {
      return ConsumeOutcome::Timeout;
    }
    if (reply.library_error == AMQP_STATUS_UNEXPECTED_STATE) {
      // A non-deliver method arrived first (for example a broker-side cancel).
      // Drain one frame so the connection stays in a known state.
      amqp_frame_t frame{};
      const int status = amqp_simple_wait_frame(connection_, &frame);
      if (status != AMQP_STATUS_OK) {
        throw std::runtime_error("read unexpected AMQP frame: " +
                                 amqp_status_message(status));
      }
      if (frame.frame_type == AMQP_FRAME_METHOD) {
        const auto method = frame.payload.method.id;
        if (method == AMQP_CHANNEL_CLOSE_METHOD ||
            method == AMQP_CONNECTION_CLOSE_METHOD) {
          throw std::runtime_error(
              "broker closed the channel while consuming");
        }
        if (method == AMQP_BASIC_CANCEL_METHOD) {
          throw std::runtime_error("broker cancelled the consumer");
        }
      }
      return ConsumeOutcome::Timeout;
    }
  }

  throw_rpc(reply, "basic.consume_message");
}

void AmqpClient::ack(std::uint64_t delivery_tag) {
  ensure_connected();
  const int status =
      amqp_basic_ack(connection_, channel_, delivery_tag, 0);
  if (status != AMQP_STATUS_OK) {
    throw std::runtime_error("basic.ack: " + amqp_status_message(status));
  }
}

void AmqpClient::nack(std::uint64_t delivery_tag, bool requeue) {
  ensure_connected();
  const int status = amqp_basic_nack(connection_, channel_, delivery_tag, 0,
                                     requeue ? 1 : 0);
  if (status != AMQP_STATUS_OK) {
    throw std::runtime_error("basic.nack: " + amqp_status_message(status));
  }
}

bool AmqpClient::publish_confirmed(const std::string& queue,
                                   const std::string& body,
                                   const std::string& message_id,
                                   int timeout_ms) {
  ensure_connected();

  ++publish_sequence_;
  const std::uint64_t sequence = publish_sequence_;

  amqp_basic_properties_t properties{};
  properties._flags = AMQP_BASIC_CONTENT_TYPE_FLAG |
                      AMQP_BASIC_DELIVERY_MODE_FLAG |
                      AMQP_BASIC_MESSAGE_ID_FLAG | AMQP_BASIC_TIMESTAMP_FLAG;
  properties.content_type = amqp_cstring_bytes("application/json");
  properties.delivery_mode = AMQP_DELIVERY_PERSISTENT;
  properties.message_id = amqp_cstring_bytes(message_id.c_str());
  properties.timestamp = static_cast<std::uint64_t>(std::time(nullptr));

  amqp_bytes_t body_bytes{};
  body_bytes.len = body.size();
  body_bytes.bytes = const_cast<char*>(body.data());

  const int status = amqp_basic_publish(
      connection_, channel_, amqp_empty_bytes,
      amqp_cstring_bytes(queue.c_str()), 0, 0, &properties, body_bytes);
  if (status != AMQP_STATUS_OK) {
    throw std::runtime_error("basic.publish: " + amqp_status_message(status));
  }

  return wait_for_confirm(sequence, timeout_ms);
}

bool AmqpClient::wait_for_confirm(std::uint64_t sequence, int timeout_ms) {
  using clock = std::chrono::steady_clock;
  const auto deadline = clock::now() + std::chrono::milliseconds(timeout_ms);

  while (clock::now() < deadline) {
    auto remaining = std::chrono::duration_cast<std::chrono::milliseconds>(
        deadline - clock::now());
    if (remaining.count() <= 0) break;
    const auto slice = std::min(remaining, std::chrono::milliseconds(500));

    struct timeval timeout {};
    timeout.tv_sec = static_cast<decltype(timeout.tv_sec)>(slice.count() / 1000);
    timeout.tv_usec = static_cast<decltype(timeout.tv_usec)>(
        (slice.count() % 1000) * 1000);

    amqp_frame_t frame{};
    const int status =
        amqp_simple_wait_frame_noblock(connection_, &frame, &timeout);
    if (status == AMQP_STATUS_TIMEOUT) continue;
    if (status != AMQP_STATUS_OK) {
      throw std::runtime_error("wait for confirm: " +
                               amqp_status_message(status));
    }
    if (frame.frame_type != AMQP_FRAME_METHOD) continue;

    const auto method = frame.payload.method.id;
    if (method == AMQP_BASIC_ACK_METHOD) {
      const auto* ack =
          static_cast<const amqp_basic_ack_t*>(frame.payload.method.decoded);
      if (ack != nullptr && ack->delivery_tag >= sequence) return true;
    } else if (method == AMQP_BASIC_NACK_METHOD) {
      const auto* nack =
          static_cast<const amqp_basic_nack_t*>(frame.payload.method.decoded);
      if (nack != nullptr && nack->delivery_tag >= sequence) return false;
    } else if (method == AMQP_BASIC_RETURN_METHOD) {
      return false;
    } else if (method == AMQP_CHANNEL_CLOSE_METHOD ||
               method == AMQP_CONNECTION_CLOSE_METHOD) {
      throw std::runtime_error(
          "broker closed the channel while waiting for a confirmation");
    }
  }
  return false;
}

void AmqpClient::throw_rpc(const amqp_rpc_reply_t& reply,
                           const char* context) {
  std::string message(context);
  switch (reply.reply_type) {
    case AMQP_RESPONSE_NORMAL:
      message += ": unexpected normal reply";
      break;
    case AMQP_RESPONSE_LIBRARY_EXCEPTION:
      message += ": ";
      message += amqp_status_message(reply.library_error);
      break;
    case AMQP_RESPONSE_SERVER_EXCEPTION: {
      char method[16];
      std::snprintf(method, sizeof(method), "0x%08x", reply.reply.id);
      message += ": broker exception method ";
      message += method;
      break;
    }
    case AMQP_RESPONSE_NONE:
      message += ": no response from broker";
      break;
    default:
      message += ": unknown AMQP error";
      break;
  }
  throw std::runtime_error(message);
}

void AmqpClient::check_rpc(const amqp_rpc_reply_t& reply,
                           const char* context) {
  if (reply.reply_type != AMQP_RESPONSE_NORMAL) {
    throw_rpc(reply, context);
  }
}

}  // namespace apvs
