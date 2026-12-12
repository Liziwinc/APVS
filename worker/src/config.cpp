#include "config.h"

#include <cstdlib>
#include <filesystem>
#include <stdexcept>
#include <string>
#include <unistd.h>

namespace apvs {
namespace {

std::string trim(const std::string& value) {
  const auto begin = value.find_first_not_of(" \t\r\n");
  if (begin == std::string::npos) return {};
  const auto end = value.find_last_not_of(" \t\r\n");
  return value.substr(begin, end - begin + 1);
}

std::string env_value(const char* name, const std::string& fallback) {
  const char* raw = std::getenv(name);
  if (raw == nullptr) return fallback;
  const std::string value = trim(raw);
  return value.empty() ? fallback : value;
}

int positive_int(const char* name, const std::string& fallback, int min_value,
                 int max_value) {
  const std::string raw = env_value(name, fallback);
  int value = 0;
  try {
    std::size_t consumed = 0;
    value = std::stoi(raw, &consumed);
    if (consumed != raw.size()) throw std::invalid_argument("trailing data");
  } catch (const std::exception&) {
    throw std::runtime_error(std::string(name) + " must be an integer, got \"" +
                             raw + "\"");
  }
  if (value < min_value || value > max_value) {
    throw std::runtime_error(std::string(name) + " must be in [" +
                             std::to_string(min_value) + ", " +
                             std::to_string(max_value) + "], got " +
                             std::to_string(value));
  }
  return value;
}

std::string validate_name(const char* env_name, const std::string& value) {
  if (value.empty()) {
    throw std::runtime_error(std::string(env_name) + " must not be empty");
  }
  if (value.size() > 255) {
    throw std::runtime_error(std::string(env_name) +
                             " must not exceed 255 bytes");
  }
  for (unsigned char c : value) {
    if (c < 0x20 || c == 0x7f) {
      throw std::runtime_error(std::string(env_name) +
                               " must not contain control characters");
    }
  }
  return value;
}

int hex_value(char c) {
  if (c >= '0' && c <= '9') return c - '0';
  if (c >= 'a' && c <= 'f') return c - 'a' + 10;
  if (c >= 'A' && c <= 'F') return c - 'A' + 10;
  return -1;
}

std::string percent_decode(const std::string& input) {
  std::string output;
  output.reserve(input.size());
  for (std::size_t i = 0; i < input.size(); ++i) {
    if (input[i] != '%') {
      output.push_back(input[i]);
      continue;
    }
    if (i + 2 >= input.size()) {
      throw std::runtime_error(
          "RABBITMQ_URL contains an incomplete percent-escape");
    }
    const int high = hex_value(input[i + 1]);
    const int low = hex_value(input[i + 2]);
    if (high < 0 || low < 0) {
      throw std::runtime_error(
          "RABBITMQ_URL contains an invalid percent-escape");
    }
    output.push_back(static_cast<char>((high << 4) | low));
    i += 2;
  }
  return output;
}

std::string vhost_from_path(const std::string& path) {
  if (path.empty()) return "/";
  std::string decoded = percent_decode(path);
  if (decoded == "/") return "/";
  if (!decoded.empty() && decoded.front() == '/') {
    decoded.erase(decoded.begin());
  }
  return decoded.empty() ? "/" : decoded;
}

std::string default_worker_id() {
  char hostname[256];
  if (::gethostname(hostname, sizeof(hostname)) == 0) {
    hostname[sizeof(hostname) - 1] = '\0';
    if (hostname[0] != '\0') return std::string(hostname);
  }
  return "cpp-worker";
}

}  // namespace

AmqpUrl parse_amqp_url(const std::string& url) {
  constexpr const char* kAmqpPrefix = "amqp://";
  constexpr const char* kAmqpsPrefix = "amqps://";

  if (url.rfind(kAmqpsPrefix, 0) == 0) {
    throw std::runtime_error(
        "RABBITMQ_URL uses amqps://, but TLS is not supported; use amqp://");
  }
  if (url.rfind(kAmqpPrefix, 0) != 0) {
    throw std::runtime_error("RABBITMQ_URL must start with amqp://");
  }

  const std::string rest = url.substr(std::char_traits<char>::length(kAmqpPrefix));
  const auto slash = rest.find('/');
  const std::string authority =
      slash == std::string::npos ? rest : rest.substr(0, slash);
  const std::string path =
      slash == std::string::npos ? std::string() : rest.substr(slash + 1);

  if (authority.empty()) {
    throw std::runtime_error("RABBITMQ_URL has no host");
  }

  AmqpUrl result;
  std::string host_port = authority;

  const auto at = authority.rfind('@');
  if (at != std::string::npos) {
    const std::string userinfo = authority.substr(0, at);
    host_port = authority.substr(at + 1);
    const auto colon = userinfo.find(':');
    if (colon == std::string::npos) {
      result.username = percent_decode(userinfo);
    } else {
      result.username = percent_decode(userinfo.substr(0, colon));
      result.password = percent_decode(userinfo.substr(colon + 1));
    }
  }

  if (host_port.empty()) {
    throw std::runtime_error("RABBITMQ_URL has no host");
  }

  std::string host;
  std::string port_text;
  if (host_port.front() == '[') {
    const auto close = host_port.find(']');
    if (close == std::string::npos) {
      throw std::runtime_error("RABBITMQ_URL has an invalid IPv6 host");
    }
    host = host_port.substr(1, close - 1);
    if (close + 1 < host_port.size()) {
      if (host_port[close + 1] != ':') {
        throw std::runtime_error("RABBITMQ_URL has an invalid host");
      }
      port_text = host_port.substr(close + 2);
    }
  } else {
    const auto colon = host_port.rfind(':');
    if (colon == std::string::npos) {
      host = host_port;
    } else {
      host = host_port.substr(0, colon);
      port_text = host_port.substr(colon + 1);
    }
  }

  if (host.empty()) {
    throw std::runtime_error("RABBITMQ_URL has no host");
  }
  result.host = host;

  if (!port_text.empty()) {
    int port = 0;
    try {
      std::size_t consumed = 0;
      port = std::stoi(port_text, &consumed);
      if (consumed != port_text.size()) throw std::invalid_argument("trailing");
    } catch (const std::exception&) {
      throw std::runtime_error("RABBITMQ_URL has an invalid port");
    }
    if (port <= 0 || port > 65535) {
      throw std::runtime_error("RABBITMQ_URL port must be in [1, 65535]");
    }
    result.port = port;
  }

  result.vhost = vhost_from_path(path);
  if (result.username.empty()) {
    result.username = "guest";
  }
  return result;
}

Config load_config() {
  Config config;
  config.amqp = parse_amqp_url(
      env_value("RABBITMQ_URL", "amqp://guest:guest@rabbitmq:5672/"));

  config.worker_id = validate_name(
      "WORKER_ID", env_value("WORKER_ID", default_worker_id()));

  const std::string data_dir = env_value("DATA_DIR", "/data");
  const std::filesystem::path data_path(data_dir);
  if (!data_path.is_absolute()) {
    throw std::runtime_error("DATA_DIR must be an absolute path, got \"" +
                             data_dir + "\"");
  }
  config.data_dir = data_path.lexically_normal().string();

  config.tasks_queue =
      validate_name("WORKER_TASKS_QUEUE", env_value("WORKER_TASKS_QUEUE",
                                                    "image_tasks"));
  config.results_queue =
      validate_name("WORKER_RESULTS_QUEUE", env_value("WORKER_RESULTS_QUEUE",
                                                      "image_results"));
  config.consume_timeout_ms =
      positive_int("WORKER_CONSUME_TIMEOUT_MS", "1000", 1, 3600000);
  config.confirm_timeout_ms =
      positive_int("WORKER_CONFIRM_TIMEOUT_MS", "30000", 1, 3600000);
  config.jpeg_quality = positive_int("WORKER_JPEG_QUALITY", "90", 1, 100);

  return config;
}

}  // namespace apvs
