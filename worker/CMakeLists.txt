cmake_minimum_required(VERSION 3.16)
project(apvs_worker LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

find_package(OpenMP REQUIRED)
find_package(Threads REQUIRED)
find_package(PkgConfig REQUIRED)
pkg_check_modules(RABBITMQ REQUIRED IMPORTED_TARGET librabbitmq)

add_executable(apvs-worker
  src/amqp_client.cpp
  src/config.cpp
  src/filters.cpp
  src/image.cpp
  src/main.cpp
  src/message.cpp
)

target_include_directories(apvs-worker PRIVATE
  ${CMAKE_CURRENT_SOURCE_DIR}/src
  ${CMAKE_CURRENT_SOURCE_DIR}/third_party
)

target_link_libraries(apvs-worker PRIVATE
  PkgConfig::RABBITMQ
  OpenMP::OpenMP_CXX
  Threads::Threads
)

target_compile_options(apvs-worker PRIVATE -Wall -Wextra -Wpedantic)

option(APVS_BUILD_TESTS "Build worker unit tests" OFF)
if(APVS_BUILD_TESTS)
  enable_testing()

  add_executable(worker_tests
    tests/worker_tests.cpp
    src/filters.cpp
    src/message.cpp
  )

  target_include_directories(worker_tests PRIVATE
    ${CMAKE_CURRENT_SOURCE_DIR}/src
    ${CMAKE_CURRENT_SOURCE_DIR}/third_party
  )

  target_link_libraries(worker_tests PRIVATE OpenMP::OpenMP_CXX)
  target_compile_options(worker_tests PRIVATE -Wall -Wextra -Wpedantic)

  add_test(NAME worker_tests COMMAND worker_tests)
endif()
