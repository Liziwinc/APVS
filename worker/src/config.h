#pragma once

#include <string>

namespace apvs {

struct AmqpUrl {
  std::string host = "localhost";
  int port = 5672;
  std::string username = "guest";
  std::string password = "guest";
  std::string vhost = "/";
};

struct Config {
  AmqpUrl amqp;
  std::string worker_id;
  std::string data_dir = "/data";
  std::string tasks_queue = "image_tasks";
  std::string results_queue = "image_results";
  int consume_timeout_ms = 1000;
  int confirm_timeout_ms = 30000;
  int jpeg_quality = 90;
};

Config load_config();
AmqpUrl parse_amqp_url(const std::string& url);

}  // namespace apvs
