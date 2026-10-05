// Copyright 2018 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#ifndef COBALT_SRC_PUBLIC_LIB_HTTP_CLIENT_H_
#define COBALT_SRC_PUBLIC_LIB_HTTP_CLIENT_H_

#include <future>
#include <map>

#include "src/public/lib/status.h"
#include "src/public/lib/statusor/statusor.h"

namespace cobalt::lib {

using cobalt::Status;
using lib::statusor::StatusOr;

// HTTPResponse contains the response from the server.
//
// This class is move-only since response may be large.
class HTTPResponse {
 public:
  std::string response;
  Status status;
  int64_t http_code = 0;
  std::map<std::string, std::string> headers;

  HTTPResponse() = default;
  HTTPResponse(std::string response, Status status, int64_t http_code,
               std::map<std::string, std::string> headers = std::map<std::string, std::string>())
      : response(std::move(response)),
        status(std::move(status)),
        http_code(http_code),
        headers(std::move(headers)) {}

  HTTPResponse(HTTPResponse&&) = default;
  HTTPResponse& operator=(HTTPResponse&&) = default;

  HTTPResponse(const HTTPResponse&) = delete;
  HTTPResponse& operator=(const HTTPResponse&) = delete;
};

// HTTPRequest contains information used to make an HTTP request.
//
// This class is non-copyable since url/body may be large.
class HTTPRequest {
 public:
  std::string url;
  std::string body;
  std::map<std::string, std::string> headers;

  explicit HTTPRequest(std::string url, std::string body = "")
      : url(std::move(url)), body(std::move(body)) {}
  HTTPRequest(HTTPRequest&&) = default;
  HTTPRequest& operator=(HTTPRequest&&) = default;

  HTTPRequest(const HTTPRequest&) = delete;
  HTTPRequest& operator=(const HTTPRequest&) = delete;
};

// HTTPClient should implement *either* Post or PostSync, and *either* Get or GetSync. If one is
// implemented, the other will be implemented based on the other.
class HTTPClient {
 public:
  // Post an HTTPRequest which will timeout after |timeout_ms| milliseconds.
  virtual std::future<StatusOr<HTTPResponse>> Post(HTTPRequest request,
                                                   std::chrono::steady_clock::time_point deadline) {
    return std::async(
        std::launch::async,
        [this, request = std::move(request), deadline]() mutable -> StatusOr<HTTPResponse> {
          return PostSync(std::move(request), deadline);
        });
  }

  virtual StatusOr<HTTPResponse> PostSync(HTTPRequest request,
                                          std::chrono::steady_clock::time_point deadline) {
    return Post(std::move(request), deadline).get();
  }

  // Send an HTTP GET request which will timeout after |deadline|.
  virtual std::future<StatusOr<HTTPResponse>> Get(HTTPRequest request,
                                                  std::chrono::steady_clock::time_point deadline) {
    return std::async(
        std::launch::async,
        [this, request = std::move(request), deadline]() mutable -> StatusOr<HTTPResponse> {
          return GetSync(std::move(request), deadline);
        });
  }

  virtual StatusOr<HTTPResponse> GetSync(HTTPRequest request,
                                         std::chrono::steady_clock::time_point deadline) {
    return Get(std::move(request), deadline).get();
  }

  virtual ~HTTPClient() = default;
};

class EmptyHTTPClient : public HTTPClient {
 public:
  static constexpr int64_t kHttpOk = 200;

  StatusOr<HTTPResponse> PostSync(HTTPRequest /*request*/,
                                  std::chrono::steady_clock::time_point /*deadline*/) override {
    return HTTPResponse("", Status::OkStatus(), kHttpOk);
  }

  StatusOr<HTTPResponse> GetSync(HTTPRequest /*request*/,
                                 std::chrono::steady_clock::time_point /*deadline*/) override {
    return HTTPResponse("", Status::OkStatus(), kHttpOk);
  }
};

}  // namespace cobalt::lib

#endif  // COBALT_SRC_PUBLIC_LIB_HTTP_CLIENT_H_
